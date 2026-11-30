const APP_BASE_URL = (
  process.env.NEXT_PUBLIC_WHATSMATE_APP_URL || 'http://localhost:8080'
).replace(/\/$/, '');

export default function ClosingCta() {
  return (
    <>
      <section id="cta" className="mx-auto max-w-[780px] px-5 py-20 text-center sm:px-8 sm:py-28">
        <h2 className="font-head text-[clamp(1.9rem,4.5vw,3.1rem)] font-extrabold tracking-tight text-ink">
          Your next customer is typing.
        </h2>
        <p className="mx-auto mt-3 max-w-[440px] text-base text-muted">
          Start your 14-day free trial — no credit card, no setup lock-in.
        </p>

        <div className="mt-8 flex flex-wrap items-center justify-center gap-3.5">
          <a
            href={`${APP_BASE_URL}/login`}
            className="inline-flex items-center justify-center rounded-full bg-bar-green px-7 py-3.5 text-sm font-semibold text-white transition-transform hover:-translate-y-0.5"
          >
            Start trial
          </a>
          <a
            href="#explainer-video"
            className="inline-flex items-center justify-center rounded-full border-[1.5px] border-line bg-card px-7 py-3.5 text-sm font-semibold text-ink transition-colors hover:border-accent hover:text-accent"
          >
            Talk to us
          </a>
        </div>
      </section>

      <footer className="border-t-[1.5px] border-line py-8 text-center text-xs text-muted">
        <div className="mx-auto max-w-[1200px] px-5">
          © 2026 WhatsMate. Built on{' '}
          <a
            href="https://github.com/shridarpatil/whatomate"
            target="_blank"
            rel="noreferrer"
            className="font-semibold text-accent underline"
          >
            Whatomate
          </a>
          .
        </div>
      </footer>
    </>
  );
}
