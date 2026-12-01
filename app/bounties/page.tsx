import type { Metadata } from "next";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import { bountyBriefs, bountyRepository } from "../bounty-briefs";
import { Wordmark } from "../components/wordmark";
import "@fontsource/instrument-serif/latin-400.css";
import "../landing.css";

export const metadata: Metadata = {
  title: "Contribution bounties",
  description: "Browse scoped contributions to Realm and the Gno ecosystem, with deliverables and acceptance criteria.",
};

export default function ContributionBounties() {
  return <div className="landing">
    <a className="pill skip-link" href="#contribution-bounties">Skip to content</a>
    <header className="landing-header">
      <div className="landing-width brief-nav">
        <Wordmark />
        <a className="pill" href="/console">Open console <ArrowUpRight aria-hidden="true" /></a>
      </div>
    </header>
    <main id="contribution-bounties" className="landing-width briefs-page">
      <header className="briefs-intro">
        <h1>Contribution bounties</h1>
        <p>Explore {bountyBriefs.length} proposals for Realm and the Gno ecosystem. Maintainers set a GNOT reward and a deadline when they fund a brief.</p>
        <div className="actions">
          <a className="pill primary" href="/console?workspace=live#bounties">View funded bounties <ArrowRight aria-hidden="true" /></a>
          <a className="pill" href={bountyRepository}>View source <ArrowUpRight aria-hidden="true" /></a>
        </div>
      </header>
      <section className="briefs-grid" aria-label="Contribution briefs">
        {bountyBriefs.map(brief => <article className="panel brief-card" id={brief.id} key={brief.id}>
          <span className="tag neutral">{brief.area}</span>
          <h2>{brief.title}</h2>
          <p>{brief.description}</p>
          <h3>Acceptance criteria</h3>
          <ul>{brief.acceptance.map(criterion => <li key={criterion}>{criterion}</li>)}</ul>
          <a className="pill" aria-label={"Open funding form for " + brief.title}
            href={"/console?workspace=live#bounties/brief-" + brief.id}>Open funding form <ArrowRight aria-hidden="true" /></a>
        </article>)}
      </section>
    </main>
  </div>;
}
