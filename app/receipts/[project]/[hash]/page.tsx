import { ArrowDownToLine, ArrowLeft, ShieldCheck } from "lucide-react";
import { createHash } from "node:crypto";
import { Heading, Tag } from "../../../components/dashboard";
import { Value } from "../../../components/shared";
import type { Receipt, Report } from "../../../data";
import { date } from "../../../data";

export const dynamic = "force-dynamic";

const API = process.env.REALM_API_URL || process.env.REALM_PUBLIC_ORIGIN || "http://127.0.0.1:7071";

export default async function VerificationPage({ params }: { params: Promise<{ project: string; hash: string }> }) {
  const { project, hash } = await params;
  if (!/^[a-z0-9-]{1,48}$/.test(project) || !/^[a-f0-9]{64}$/.test(hash)) {
    return <ReceiptFrame><p className="excerpt">This verification link is invalid.</p></ReceiptFrame>;
  }
  let receipt: Receipt | undefined;
  let report: Report | undefined;
  let valid = false;
  let failed = false;
  try {
    const [receiptResponse, artifact] = await Promise.all([
      fetch(API + "/api/projects/" + project + "/receipts/" + hash, { cache: "no-store", signal: AbortSignal.timeout(6500) }),
      fetch(API + "/api/artifacts/report/" + hash, { cache: "no-store", signal: AbortSignal.timeout(6500) }),
    ]);
    if (receiptResponse.ok) receipt = await receiptResponse.json();
    failed = !receiptResponse.ok && receiptResponse.status !== 404;
    if (artifact.ok && receipt) {
      const bytes = Buffer.from(await artifact.arrayBuffer());
      if (createHash("sha256").update(bytes).digest("hex") === receipt.report) {
        report = JSON.parse(bytes.toString("utf8"));
        valid = report?.sourceHash === receipt.source && report?.target === receipt.target;
      }
    }
  } catch {
    failed = true;
  }
  return <ReceiptFrame>
    {!receipt ? <p className="excerpt">{failed ? "The configured Gno network is unavailable." : "This receipt was not found on the configured network."}</p> : <>
      <div className="actions"><Tag tone={receipt.revoked ? "rose" : "blue"}>{receipt.revoked ? "Revoked" : "Active onchain receipt"}</Tag>
        <Tag tone={valid ? "lilac" : "neutral"}>{valid ? "Artifact matches" : "Artifact unverified"}</Tag></div>
      <dl>
        <Value label="Project">{receipt.project}</Value><Value label="Gno package">{receipt.target}</Value>
        <Value label="Publisher">{receipt.publisher}</Value><Value label="Published">{date(receipt.created)}</Value>
        <Value label="Source SHA-256"><code>{receipt.source}</code></Value>
        <Value label="Report SHA-256"><code>{receipt.report}</code></Value>
        {valid && report && <><Value label="Guard version">{report.version}</Value><Value label="Findings">{report.findings.length}</Value>
          <Value label="Gno tests">{report.test?.status || "Not run"}</Value></>}
      </dl>
      {valid && <a className="pill" href={"/api/artifacts/report/" + hash} download={hash + ".json"}><ArrowDownToLine /> Download report</a>}
      <p className="excerpt">Hash the downloaded bytes with SHA-256 and compare the result with the onchain report digest. The receipt records who published the report.</p>
    </>}
  </ReceiptFrame>;
}

function ReceiptFrame({ children }: { children: React.ReactNode }) {
  return <main className="receipt-frame">
    <div className="view-header"><h1>Verification receipt</h1><a className="pill" href="/console?workspace=live#guard"><ArrowLeft /> Realm Guard</a></div>
    <section className="panel view-panel"><Heading icon={<ShieldCheck />} title="Receipt details" />{children}</section>
  </main>;
}
