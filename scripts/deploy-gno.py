#!/usr/bin/env python3
"""Stage, submit, and verify versioned Realm Gno packages."""
import argparse
import base64
import hashlib
import json
import re
import subprocess
import time
import tomllib
from pathlib import Path
from urllib.parse import urlparse
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
ONYX = "https://rpc.onyx.testnets.gno.land"
ADDRESS = re.compile(r"g1[023456789acdefghjklmnpqrstuvwxyz]{38}")
NAMESPACE = re.compile(r"[a-z][a-z0-9_]*(/[a-z][a-z0-9_]*)*")


def source_digest(sources):
    entries = {name: hashlib.sha256(body).hexdigest() for name, body in sources.items()}
    return hashlib.sha256(json.dumps(entries, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def package_sources(directory):
    return {
        path.name: path.read_bytes()
        for path in directory.glob("*.gno")
        if not path.name.endswith(("_test.gno", "_filetest.gno"))
    }


def write_json(path, value):
    temp = path.with_suffix(".tmp")
    temp.write_text(json.dumps(value, indent=2) + "\n")
    temp.replace(path)


def prepare(namespace, out):
    if not NAMESPACE.fullmatch(namespace):
        raise ValueError("invalid Gno package namespace")
    packages = {}
    for section in ("p", "r"):
        for module in sorted((ROOT / "contracts" / section).glob("*/gnomod.toml")):
            old = tomllib.loads(module.read_text())["module"]
            prefix = f"gno.land/{section}/realm/"
            if not old.startswith(prefix):
                raise ValueError(f"unexpected source namespace in {module}")
            path = f"gno.land/{section}/{namespace}/" + old.removeprefix(prefix)
            if len(path) > 128:
                raise ValueError(f"package path exceeds the Realm limit: {path}")
            relative = Path(section) / module.parent.name
            packages[old] = (path, relative, module.parent)
    if out.exists():
        raise ValueError(f"choose a new output directory: {out}")
    out.mkdir(parents=True)
    (out / "gnowork.toml").touch()
    ordered, visited, visiting = [], set(), set()

    def stage(old):
        if old in visited:
            return
        if old in visiting:
            raise ValueError(f"circular package dependency at {old}")
        visiting.add(old)
        path, relative, source_dir = packages[old]
        refs = set()
        for body in package_sources(source_dir).values():
            refs.update(re.findall(r'"(gno\.land/[pr]/realm/[a-z0-9_/]+)"', body.decode()))
        missing = refs - packages.keys()
        if missing:
            raise ValueError(f"missing staged dependencies for {path}: {', '.join(sorted(missing))}")
        refs.discard(old)
        for dependency in sorted(refs):
            stage(dependency)
        directory = out / relative
        directory.mkdir(parents=True)
        for file in source_dir.iterdir():
            if file.is_file() and (file.name == "gnomod.toml" or file.suffix == ".gno"):
                body = file.read_text()
                for kind in ("p", "r"):
                    body = body.replace(f"gno.land/{kind}/realm/", f"gno.land/{kind}/{namespace}/")
                (directory / file.name).write_text(body)
        ordered.append({
            "path": path,
            "directory": relative.as_posix(),
            "sourceHash": source_digest(package_sources(directory)),
            "dependencies": [packages[dep][0] for dep in sorted(refs)],
        })
        visiting.remove(old)
        visited.add(old)

    for old in packages:
        stage(old)
    plan = out / "plan.json"
    write_json(plan, {"namespace": namespace, "packages": ordered})
    print(f"{len(ordered)} packages staged at {plan}")


def rpc(endpoint, method, **params):
    payload = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).encode()
    req = Request(endpoint, payload, {"Content-Type": "application/json"})
    with urlopen(req, timeout=12) as response:
        envelope = json.load(response)
    if envelope.get("error"):
        raise ValueError(f"{method}: {envelope['error']}")
    return envelope["result"]


def query(endpoint, path, value=""):
    payload = base64.b64encode(value.encode()).decode()
    response = rpc(endpoint, "abci_query", path=path, data=payload, height="0", prove=False)["response"]
    base = response["ResponseBase"]
    if base.get("Error"):
        raise ValueError(f"{path} {value}: {base.get('Log') or base['Error']}")
    return base64.b64decode(base.get("Data") or "")


def metadata(endpoint, path):
    return json.loads(query(endpoint, "vm/qpkgmeta_json", path))


def check_namespace(args, plan):
    endpoint = urlparse(args.rpc)
    if args.chain_id == "onyx-1":
        if endpoint.scheme != "https" or endpoint.hostname != urlparse(ONYX).hostname:
            raise ValueError("use the official Onyx RPC for public deployment")
        owner = plan["namespace"].split("/", 1)[0]
        if not ADDRESS.fullmatch(owner):
            raise ValueError("stage with the deployer's address-based namespace for Onyx")
    elif endpoint.hostname not in ("localhost", "127.0.0.1", "::1"):
        raise ValueError("dev deployment requires a loopback RPC")
    status = rpc(args.rpc, "status")
    chain = status["node_info"]["network"]
    if chain != args.chain_id:
        raise ValueError(f"expected {args.chain_id}, RPC returned {chain}")
    return int(status["sync_info"]["latest_block_height"])


def onchain_hash(endpoint, path):
    files = query(endpoint, "vm/qfile", path).decode().split()
    sources = {
        name: query(endpoint, "vm/qfile", path + "/" + name)
        for name in files
        if name.endswith(".gno") and not name.endswith(("_test.gno", "_filetest.gno"))
    }
    if not sources:
        raise ValueError(f"{path} did not return any deployed Gno source")
    return source_digest(sources)


def wait_live(endpoint, path, timeout):
    end = time.monotonic() + timeout
    while True:
        meta = metadata(endpoint, path)
        if meta["status"] == "live":
            return meta
        if time.monotonic() >= end:
            raise ValueError(f"{path} is {meta['status']}. {meta.get('reason', '')}".rstrip())
        time.sleep(3)


def signer_address(args):
    keys = subprocess.run([args.gnokey, "list", "-home", str(args.key_home)], check=True, capture_output=True, text=True)
    for line in keys.stdout.splitlines():
        if re.match(r"\d+\.\s+" + re.escape(args.key) + r"\s+\(", line.strip()):
            match = ADDRESS.search(line)
            if match:
                return match.group()
    raise ValueError("could not find the requested deployer key")


def submit(args, package, directory):
    path = package["path"]
    cmd = [
        args.gnokey, "maketx", "addpkg", "-home", str(args.key_home), "-insecure-password-stdin",
        "-remote", args.rpc, "-chainid", args.chain_id,
        "-pkgpath", path, "-pkgdir", str(directory), "-gas-wanted", "20000000", "-gas-fee", "50000ugnot",
        args.key,
    ]
    with args.password_file.open() as stdin:
        tx = subprocess.run(cmd, stdin=stdin, capture_output=True, text=True, timeout=100)
    if tx.returncode:
        raise ValueError(f"{path}: {tx.stderr.strip() or tx.stdout.strip()}")
    match = re.search(r"TX HASH:\s+(\S+)", tx.stdout)
    if not match:
        raise ValueError(f"{path}: the RPC did not return a transaction hash")
    return base64.b64decode(match.group(1)).hex()


def run_release(args):
    plan = json.loads(args.plan.read_text())
    height = check_namespace(args, plan)
    manifest_path = args.plan.with_name(f"{args.chain_id}.json")
    anchor = rpc(args.rpc, "block", height=str(height))["block_meta"]["block_id"]["hash"]
    manifest = {
        "chainId": args.chain_id,
        "namespace": plan["namespace"],
        "rpc": args.rpc,
        "anchorHeight": height,
        "anchorHash": base64.b64decode(anchor).hex(),
        "packages": [],
    }
    entries = {}
    if manifest_path.exists():
        old = json.loads(manifest_path.read_text())
        if (old["chainId"], old["rpc"], old["namespace"]) != (args.chain_id, args.rpc, plan["namespace"]):
            raise ValueError("stored manifest belongs to another deployment")
        for key in ("anchorHash", "anchorHeight"):
            manifest[key] = old[key]
        current = rpc(args.rpc, "block", height=str(old["anchorHeight"]))["block_meta"]["block_id"]["hash"]
        if base64.b64decode(current).hex() != old["anchorHash"]:
            raise ValueError("stored release anchor does not match this chain")
        entries = {pkg["path"]: pkg for pkg in old["packages"]}

    def checkpoint(entry):
        entries[entry["path"]] = entry
        manifest["packages"] = [entries[pkg["path"]] for pkg in plan["packages"] if pkg["path"] in entries]
        write_json(manifest_path, manifest)

    if args.command == "deploy":
        address = signer_address(args)
        if args.chain_id == "onyx-1" and plan["namespace"].split("/", 1)[0] != address:
            raise ValueError("Onyx namespace does not belong to the signer")
        amount = query(args.rpc, "bank/balances/" + address).decode()
        if not re.search(r"[1-9][0-9]*ugnot", amount):
            raise ValueError(f"Testnet deployer {address} has no test GNOT")
    for package in plan["packages"]:
        path = package["path"]
        directory = args.plan.parent / package["directory"]
        if source_digest(package_sources(directory)) != package["sourceHash"]:
            raise ValueError(f"staged source changed after validation: {path}")
        meta = metadata(args.rpc, path)
        receipt = entries.get(path, {})
        tx_hash = receipt.get("txHash")
        if meta["status"] == "absent" and args.command == "deploy":
            print(f"Submitting {path}", flush=True)
            tx_hash = submit(args, package, directory)
            checkpoint({**package, "txHash": tx_hash, "status": "submitted"})
        meta = wait_live(args.rpc, path, args.wait)
        actual = onchain_hash(args.rpc, path)
        if actual != package["sourceHash"]:
            raise ValueError(f"deployed source differs from the staged release: {path}")
        checkpoint({**package, "txHash": tx_hash, "height": meta.get("height"), "status": "verified"})
        print(f"Verified {path}", flush=True)
    print(manifest_path)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    actions = parser.add_subparsers(dest="command", required=True)
    stage = actions.add_parser("prepare")
    stage.add_argument("--namespace", required=True)
    stage.add_argument("--out", required=True, type=Path)
    for action in ("deploy", "verify"):
        command = actions.add_parser(action)
        command.add_argument("--plan", required=True, type=Path)
        command.add_argument("--rpc", default=ONYX)
        command.add_argument("--chain-id", choices=("onyx-1", "dev"), default="onyx-1")
        command.add_argument("--wait", default=180 if action == "deploy" else 0, type=int)
        if action == "deploy":
            command.add_argument("--key", required=True)
            command.add_argument("--key-home", required=True, type=Path)
            command.add_argument("--password-file", required=True, type=Path)
            command.add_argument("--gnokey", default="gnokey")
    args = parser.parse_args()
    if args.command == "prepare":
        prepare(args.namespace, args.out)
    else:
        run_release(args)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, subprocess.SubprocessError) as error:
        raise SystemExit(str(error)) from None
