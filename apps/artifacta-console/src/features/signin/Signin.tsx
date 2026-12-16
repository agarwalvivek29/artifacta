import { Brand } from "../shell/Header";
import { Icon } from "../../components/Icon";
import s from "./Signin.module.css";

/** Sign-in landing (unauthenticated "/"). The button goes to the server-side
 * /login, which starts OIDC SSO (or the dev login), exactly as before. */
export function Signin() {
  return (
    <div className={s.page}>
      <header className={s.top}>
        <Brand />
        <a className={s.docsLink} href="/docs">
          Read the docs
        </a>
      </header>
      <main className={s.main}>
        <section className={s.copy}>
          <div className={s.eyebrow}>Private workspace</div>
          <h1 className={s.title}>
            Every page your agents write, one private link away.
          </h1>
          <p className={s.lede}>
            Publish from the CLI, share with your team, keep every version.
            Hosted on infrastructure you own, behind your company sign-in.
          </p>
          <div className={s.cta}>
            <a className={s.sso} href="/login">
              <Icon name="shield" size={17} />
              Continue with SSO
            </a>
            <p className={s.note}>
              You'll be sent to your company's sign-in page.
            </p>
          </div>
          <ul className={s.trust}>
            <li>
              <Icon name="lock" size={14} />
              Private by default
            </li>
            <li>
              <Icon name="eye" size={14} />
              Every view audited
            </li>
            <li>
              <Icon name="layers" size={14} />
              Versioned, never overwritten
            </li>
          </ul>
        </section>
        <div className={s.art} aria-hidden="true">
          <div className={s.cardBack}>
            <div className={s.kicker}>PAYMENTS · P99</div>
            <div className={s.big}>412 ms</div>
            <svg viewBox="0 0 200 70" width="100%" height="120">
              <path
                d="M0 50 L25 44 L50 48 L75 30 L100 36 L125 22 L150 28 L175 14 L200 18"
                fill="none"
                stroke="var(--accent)"
                strokeWidth="2"
              />
            </svg>
          </div>
          <div className={s.cardFront}>
            <div className={s.kickerAccent}>PRICING · ANALYSIS</div>
            <div className={s.serifHead}>Drop Pro. Keep Free and Team.</div>
            <div className={s.tiers}>
              <span>$0</span>
              <span className={s.struck}>$8</span>
              <span className={s.pick}>$12</span>
            </div>
          </div>
          <div className={s.term}>
            <span className={s.prompt}>$</span> artifacta publish ./pricing.html
          </div>
        </div>
      </main>
    </div>
  );
}
