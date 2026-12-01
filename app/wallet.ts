import type { Config } from "./data";
import { RealmClient } from "../sdk/typescript";

type AdenaResult<T> = { code: number; status: string; type?: string; message: string; data: T };
type Account = { address: string; chainId?: string };
type Network = { chainId?: string };
type Signature = { signed?: { chain_id?: string }; signature: { signature: string; pubKey: { value: string } } };
type Contract = {
  messages: { type: "/vm.m_call"; value: { caller: string; pkg_path: string; func: string; args: string[]; send: string } }[];
  networkInfo: { chainId: string; rpcUrl: string };
};
type Tx = { hash?: string; deliver_tx?: { code?: number; log?: string }; check_tx?: { code?: number; log?: string } };
type Adena = {
  AddEstablish(name: string, chainIds?: string[]): Promise<AdenaResult<unknown>>;
  GetAccount(): Promise<AdenaResult<Account>>;
  GetNetwork?(): Promise<AdenaResult<Network>>;
  SignArbitrary?(params: { signer: string; data: string }): Promise<AdenaResult<Signature>>;
  DoContract(contract: Contract): Promise<AdenaResult<Tx>>;
};

declare global {
  interface Window { adena?: Adena }
}

function wallet() {
  if (!window.adena) throw new Error("Install the Adena browser extension to connect a wallet.");
  return window.adena;
}

function successful(result: AdenaResult<unknown>) {
  return result.status === "success" || result.code === 0;
}

function unwrap<T>(result: AdenaResult<T>): T {
  if (!successful(result)) {
    throw new Error(result.message || "Adena declined the request.");
  }
  return result.data;
}

async function walletIdentity(provider: Adena) {
  const account = unwrap(await provider.GetAccount());
  if (!account?.address) throw new Error("Select an account in Adena and reconnect.");
  const network = await provider.GetNetwork?.();
  const chainId = network && successful(network) ? network.data?.chainId || account.chainId : account.chainId;
  return { address: account.address, chainId };
}

function checkChain(actual: string | undefined, expected: string) {
  if (actual && actual !== expected) {
    throw new Error("Adena reports chain " + actual + ". Select chain " + expected + " and reconnect.");
  }
}

export async function request<T>(path: string, body?: object): Promise<T> {
  return new RealmClient().request<T>(path, body);
}

export async function connect(config: Config) {
  const provider = wallet();
  const established = await provider.AddEstablish("Realm", [config.chainId]);
  if (established.type !== "ALREADY_CONNECTED") unwrap(established);
  const account = await walletIdentity(provider);
  checkChain(account.chainId, config.chainId);
  if (!provider.SignArbitrary) throw new Error("Update Adena to a version that supports wallet sign-in and reconnect.");
  const { nonce, message } = await request<{ nonce: string; message: string }>("auth/challenge", { address: account.address });
  const signed = unwrap(await provider.SignArbitrary({ signer: account.address, data: message }));
  // Realm's API verifies the signature against the configured chain even when
  // the extension omits the chain ID from its account and network responses.
  checkChain(signed.signed?.chain_id, config.chainId);
  await request("auth/session", { nonce, publicKey: signed.signature.pubKey.value, signature: signed.signature.signature });
  return account.address;
}

export async function transact(config: Config, address: string, realm: string, func: string, args: string[], send = "") {
  const provider = wallet();
  const account = await walletIdentity(provider);
  checkChain(account.chainId, config.chainId);
  if (!account.chainId) throw new Error("Adena did not report its active chain ID. Refresh the page and reconnect before signing.");
  if (account.address !== address) throw new Error("Reconnect Realm with the account signing this transaction.");
  const result = unwrap(await provider.DoContract({
    messages: [{ type: "/vm.m_call", value: { caller: address, pkg_path: realm, func, args, send } }],
    networkInfo: { chainId: config.chainId, rpcUrl: config.rpc },
  }));
  for (const stage of [result.check_tx, result.deliver_tx]) {
    if (stage?.code) throw new Error(stage.log || "The Gno chain rejected the transaction.");
  }
  return result.hash || "";
}
