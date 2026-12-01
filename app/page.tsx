import Image from "next/image";
import { ArrowDown, ArrowRight, ArrowUpRight, Boxes, BriefcaseBusiness, ShieldCheck } from "lucide-react";
import { LegacyConsoleLink } from "./components/legacy-console-link";
import { Wordmark } from "./components/wordmark";
import "@fontsource/instrument-serif/latin-400.css";
import "@fontsource/instrument-serif/latin-400-italic.css";
import "./landing.css";

const modules = [
  {
    name: "Realm Kit", href: "/console#kit", link: "Browse packages", color: "blue", icon: Boxes,
    description: "Inspect and reuse Gno libraries for permissions, governance, payments, and verification.",
  },
  {
    name: "Realm Guard", href: "/console#guard", link: "Explore verification", color: "lilac", icon: ShieldCheck,
    description: "Check Gno source against a deployment and publish a receipt others can verify.",
  },
  {
    name: "Realm Bounties", href: "/bounties", link: "Explore contribution briefs", color: "rose", icon: BriefcaseBusiness,
    description: "Fund milestones with GNOT, review submissions, and release payments from escrow.",
  },
];

export default function Home() {
  return <div className="landing">
    <LegacyConsoleLink />
    <a className="pill skip-link" href="#main-content">Skip to content</a>
    <header className="landing-header">
      <div className="landing-width landing-navigation">
        <Wordmark />
        <nav aria-label="Site navigation">
          <a href="#platform">Platform</a>
          <a href="#workflow">How it works</a>
        </nav>
        <a className="pill primary landing-cta" href="/console">Open console <ArrowUpRight /></a>
      </div>
    </header>
    <main id="main-content">
      <section className="landing-hero" aria-labelledby="landing-title">
        <div className="landing-width hero-layout">
          <div className="hero-copy">
            <h1 id="landing-title">Build, verify, and fund <em>Gno.land projects.</em></h1>
            <p>Reuse Gno packages, publish verification receipts, and pay contributors in GNOT from one developer workspace.</p>
            <div className="hero-actions">
              <a className="pill primary landing-cta" href="/console">Open console <ArrowRight /></a>
              <a className="hero-secondary" href="#platform">Explore the platform <ArrowDown /></a>
            </div>
          </div>
          <figure className="hero-preview">
            <Image
              src="/images/realm-console.webp"
              alt="Realm console with six workspace metrics, release readiness, recent activity, and the active project"
              width={1440}
              height={900}
              sizes="(max-width: 880px) 90vw, (max-width: 1500px) 52vw, 800px"
              preload
            />
            <figcaption>Example workspace</figcaption>
          </figure>
        </div>
      </section>

      <section className="landing-width landing-platform" id="platform" aria-labelledby="platform-title">
        <h2 id="platform-title">The Realm platform</h2>
        <div className="platform-modules">
          {modules.map(({ name, href, description, link, color, icon: Icon }) => <article className="platform-module" key={name}>
            <span className={"platform-icon " + color}><Icon aria-hidden="true" /></span>
            <h3>{name}</h3>
            <p>{description}</p>
            <a href={href}>{link} <ArrowUpRight /></a>
          </article>)}
        </div>
      </section>

      <section className="landing-workflow" id="workflow" aria-labelledby="workflow-title">
        <div className="landing-width workflow-layout">
          <div>
            <h2 id="workflow-title">From project to payout</h2>
            <a className="pill landing-cta" href="/console#projects">View projects <ArrowRight /></a>
          </div>
          <ol>
            <li><div><h3>Register a project</h3><p>Connect a Gno wallet and manage who can maintain or review the project.</p></div></li>
            <li><div><h3>Verify a deployment</h3><p>Compare deployed code with source and publish the report digest onchain.</p></div></li>
            <li><div><h3>Fund the next contribution</h3><p>Lock GNOT for milestones, review evidence, and approve a payout.</p></div></li>
          </ol>
        </div>
      </section>
    </main>
    <footer className="landing-footer">
      <div className="landing-width">
        <Wordmark />
        <nav aria-label="Footer navigation">
          <a href="https://docs.gno.land/">Gno.land docs <ArrowUpRight /></a>
          <a href="/console">Developer console <ArrowRight /></a>
        </nav>
      </div>
    </footer>
  </div>;
}
