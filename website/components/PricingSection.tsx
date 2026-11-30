'use client';

import { useEffect, useRef, useState } from 'react';

export type BillingCycle = 'monthly' | 'yearly';

interface PricingSectionProps {
  billing: BillingCycle;
  onBillingChange: (mode: BillingCycle) => void;
}

interface PlanDef {
  name: string;
  monthly: number;
  yearly: number;
  features: string[];
  revealStep: number;
}

const PLANS: PlanDef[] = [
  {
    name: 'Starter',
    monthly: 999,
    yearly: 799,
    features: ['3 agents', 'Shared inbox', 'Canned /shortcuts', 'Basic analytics'],
    revealStep: 3,
  },
  {
    name: 'Growth',
    monthly: 2999,
    yearly: 2399,
    features: ['10 agents', 'Templates & campaigns', 'Chatbot & AI', 'WhatsApp Flows'],
    revealStep: 4,
  },
  {
    name: 'Scale',
    monthly: 7999,
    yearly: 6399,
    features: ['Unlimited agents', 'Voice calls & IVR', 'SSO & custom roles', 'White-label branding'],
    revealStep: 5,
  },
];

function formatINR(val: number) {
  return '₹' + val.toLocaleString('en-IN');
}

function CountUpPrice({
  target,
  active,
  reducedMotion,
}: {
  target: number;
  active: boolean;
  reducedMotion: boolean;
}) {
  const [display, setDisplay] = useState(reducedMotion ? target : 0);
  const prevRef = useRef(reducedMotion ? target : 0);

  useEffect(() => {
    if (reducedMotion) {
      setDisplay(target);
      prevRef.current = target;
      return;
    }
    if (!active) {
      setDisplay(0);
      prevRef.current = 0;
      return;
    }

    const startVal = prevRef.current;
    const diff = target - startVal;
    if (diff === 0) return;

    const duration = 280;
    const startTime = performance.now();
    let raf = 0;

    const tick = (now: number) => {
      const p = Math.min(1, (now - startTime) / duration);
      const eased = 1 - Math.pow(1 - p, 3);
      const next = p >= 1 ? target : Math.round(startVal + diff * eased);
      setDisplay(next);
      prevRef.current = next;
      if (p < 1) raf = requestAnimationFrame(tick);
    };

    raf = requestAnimationFrame(tick);
    const snapTimer = window.setTimeout(() => {
      setDisplay(target);
      prevRef.current = target;
    }, duration + 40);

    return () => {
      cancelAnimationFrame(raf);
      window.clearTimeout(snapTimer);
    };
  }, [target, active, reducedMotion]);

  return <>{formatINR(display)}</>;
}

export default function PricingSection({ billing, onBillingChange }: PricingSectionProps) {
  const scrollWrapRef = useRef<HTMLDivElement>(null);
  const chatAreaRef = useRef<HTMLDivElement>(null);
  const [revealIndex, setRevealIndex] = useState(0);
  const [progress, setProgress] = useState(0);
  const [reducedMotion, setReducedMotion] = useState(false);

  useEffect(() => {
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
    setReducedMotion(mq.matches);
    if (mq.matches) {
      setRevealIndex(8);
      setProgress(100);
      return;
    }

    let rafId: number | null = null;

    const update = () => {
      rafId = null;
      const el = scrollWrapRef.current;
      if (!el) return;

      const rect = el.getBoundingClientRect();
      const scrollable = el.offsetHeight - window.innerHeight;
      if (scrollable <= 0) return;

      const raw = Math.max(0, Math.min(1, -rect.top / scrollable));
      const nextStep = Math.floor(raw * 9);
      setRevealIndex(nextStep);
      setProgress(Math.round(raw * 100));
    };

    const onScroll = () => {
      if (rafId !== null) return;
      rafId = requestAnimationFrame(update);
    };

    window.addEventListener('scroll', onScroll, { passive: true });
    update();

    return () => {
      window.removeEventListener('scroll', onScroll);
      if (rafId !== null) cancelAnimationFrame(rafId);
    };
  }, []);

  useEffect(() => {
    const area = chatAreaRef.current;
    if (area && !reducedMotion) {
      area.scrollTo({ top: area.scrollHeight, behavior: 'smooth' });
    }
  }, [revealIndex, reducedMotion]);

  const captionStep = revealIndex >= 6 ? 2 : revealIndex >= 3 ? 1 : 0;

  return (
    <section id="pricing" className="pt-16 sm:pt-24">
      {/* 5. Pricing intro */}
      <div className="mx-auto max-w-[1000px] px-5 text-center sm:px-8">
        <h2 className="font-head text-[clamp(1.85rem,4vw,2.85rem)] font-extrabold tracking-tight text-ink">
          Now, what does it cost?
        </h2>
        <p className="mx-auto mt-3 max-w-[460px] text-base text-muted">
          Flat workspace pricing with no per-message markup. Demo placeholder prices shown below.
        </p>

        {/* Monthly / Yearly Toggle */}
        <div
          className="mt-7 inline-flex items-center rounded-full border-[1.5px] border-line bg-card p-1"
          role="group"
          aria-label="Billing frequency"
        >
          <button
            type="button"
            aria-pressed={billing === 'monthly'}
            onClick={() => onBillingChange('monthly')}
            className={`rounded-full px-5 py-2 text-sm font-semibold transition-colors ${
              billing === 'monthly'
                ? 'bg-accent text-white'
                : 'text-muted hover:text-ink'
            }`}
          >
            Monthly
          </button>
          <button
            type="button"
            aria-pressed={billing === 'yearly'}
            onClick={() => onBillingChange('yearly')}
            className={`inline-flex items-center gap-2 rounded-full px-5 py-2 text-sm font-semibold transition-colors ${
              billing === 'yearly'
                ? 'bg-accent text-white'
                : 'text-muted hover:text-ink'
            }`}
          >
            <span>Yearly</span>
            <span
              className={`rounded-full px-2 py-0.5 text-[11px] font-bold ${
                billing === 'yearly'
                  ? 'bg-white/20 text-white'
                  : 'bg-accent/15 text-accent'
              }`}
            >
              20% off
            </span>
          </button>
        </div>
      </div>

      {/* 6. Signature moment: pricing as a WhatsApp chat */}
      <div
        ref={scrollWrapRef}
        className={reducedMotion ? 'relative py-12' : 'relative mt-8 min-h-[430vh]'}
        aria-label="Interactive pricing chat"
      >
        <div
          className={
            reducedMotion
              ? 'mx-auto flex max-w-[1040px] flex-col items-center justify-center gap-8 px-5 lg:flex-row lg:gap-14'
              : 'sticky top-16 mx-auto flex min-h-[calc(100vh-4rem)] max-w-[1040px] flex-col items-center justify-center gap-5 px-4 py-4 sm:px-8 lg:flex-row lg:gap-16'
          }
        >
          {/* Left captions (sits above phone on mobile) */}
          <div className="w-full max-w-[360px] text-center lg:text-left" aria-live="polite">
            {captionStep === 0 && (
              <div>
                <h3 className="font-head text-xl font-extrabold text-ink sm:text-2xl">
                  Your team asks…
                </h3>
                <p className="mt-2 text-sm text-muted sm:text-base">
                  “Hi! We’re a team of five. What does WhatsMate cost?”
                </p>
              </div>
            )}
            {captionStep === 1 && (
              <div>
                <h3 className="font-head text-xl font-extrabold text-ink sm:text-2xl">
                  Three clear plans arrive
                </h3>
                <p className="mt-2 text-sm text-muted sm:text-base">
                  Starter, Growth, and Scale — switch Monthly or Yearly above to update every bubble live.
                </p>
              </div>
            )}
            {captionStep === 2 && (
              <div>
                <h3 className="font-head text-xl font-extrabold text-ink sm:text-2xl">
                  “Can we try it first?”
                </h3>
                <p className="mt-2 text-sm text-muted sm:text-base">
                  Yes, 14 days free, no card needed. Start right inside the workspace.
                </p>
              </div>
            )}

            <div
              className="mt-4 h-1.5 w-full overflow-hidden rounded-full bg-line"
              role="progressbar"
              aria-label="Pricing chat scroll progress"
              aria-valuenow={progress}
              aria-valuemin={0}
              aria-valuemax={100}
            >
              <div
                className="h-full rounded-full bg-accent transition-[width] duration-150"
                style={{ width: `${progress}%` }}
              />
            </div>

            <p className="mt-3 text-[11px] font-medium uppercase tracking-[0.08em] text-muted">
              Demo placeholder pricing
            </p>
          </div>

          {/* Right phone mockup */}
          <div
            className="flex h-[470px] w-full max-w-[350px] shrink-0 flex-col overflow-hidden rounded-[28px] border-[1.5px] border-line bg-wallpaper sm:h-[550px]"
            aria-label="WhatsApp phone showing pricing chat"
          >
            {/* WhatsApp bar */}
            <div className="flex items-center gap-3 bg-bar-green px-4 py-3 text-white">
              <div
                className="flex h-9 w-9 items-center justify-center rounded-full bg-white text-xs font-extrabold text-bar-green"
                aria-hidden="true"
              >
                W
              </div>
              <div>
                <div className="text-sm font-semibold leading-tight">WhatsMate</div>
                <div className="text-[11px] text-white/80">
                  {revealIndex === 1 ? 'typing…' : 'online'}
                </div>
              </div>
            </div>

            {/* Messages */}
            <div
              ref={chatAreaRef}
              className="flex flex-1 flex-col gap-2.5 overflow-y-auto p-3.5"
            >
              {/* 0: Customer question */}
              <div
                className={`max-w-[85%] self-start rounded-[18px] rounded-bl-sm border-[1.5px] border-line bg-bubble-in px-3.5 py-2.5 text-xs leading-relaxed text-ink transition-all duration-300 sm:text-sm ${
                  revealIndex >= 0 ? 'translate-y-0 opacity-100' : 'translate-y-3 opacity-0'
                }`}
              >
                Hi! We’re a team of five. What does WhatsMate cost?
                <div className="mt-1 text-right text-[10px] text-muted">10:31 AM</div>
              </div>

              {/* 1: Typing indicator */}
              {revealIndex === 1 && !reducedMotion && (
                <div
                  className="inline-flex items-center gap-1.5 self-end rounded-[18px] rounded-br-sm bg-bubble-out px-4 py-3"
                  aria-label="WhatsMate is typing"
                >
                  <span className="typing-dot h-2 w-2 rounded-full bg-muted" />
                  <span className="typing-dot h-2 w-2 rounded-full bg-muted" />
                  <span className="typing-dot h-2 w-2 rounded-full bg-muted" />
                </div>
              )}

              {/* 2: Short reply */}
              <div
                className={`max-w-[85%] self-end rounded-[18px] rounded-br-sm bg-bubble-out px-3.5 py-2.5 text-xs leading-relaxed text-ink transition-all duration-300 sm:text-sm ${
                  revealIndex >= 2
                    ? 'translate-y-0 opacity-100'
                    : 'pointer-events-none hidden translate-y-3 opacity-0'
                }`}
              >
                Here’s our flat monthly pricing — pick the tier that matches what your team needs:
                <div className="mt-1 text-right text-[10px] text-muted">10:31 AM</div>
              </div>

              {/* 3, 4, 5: Plan bubbles */}
              {PLANS.map((plan) => {
                const visible = revealIndex >= plan.revealStep;
                const targetPrice = billing === 'monthly' ? plan.monthly : plan.yearly;
                return (
                  <div
                    key={plan.name}
                    className={`w-[86%] self-end rounded-[18px] border-[1.5px] border-line bg-card p-3.5 transition-all duration-300 ${
                      visible
                        ? 'translate-y-0 opacity-100'
                        : 'pointer-events-none hidden translate-y-3 opacity-0'
                    }`}
                  >
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="font-head text-base font-extrabold text-ink">
                        {plan.name}
                      </span>
                      <span className="font-head text-lg font-extrabold text-accent">
                        <CountUpPrice
                          target={targetPrice}
                          active={visible}
                          reducedMotion={reducedMotion}
                        />
                        <span className="text-[11px] font-medium text-muted">/mo</span>
                      </span>
                    </div>
                    <ul className="mt-2 space-y-1 text-xs text-muted">
                      {plan.features.map((feat) => (
                        <li key={feat} className="flex items-center gap-1.5">
                          <span className="font-bold text-bar-green" aria-hidden="true">
                            ✓
                          </span>
                          <span>{feat}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                );
              })}

              {/* 6: Customer follow-up */}
              <div
                className={`max-w-[85%] self-start rounded-[18px] rounded-bl-sm border-[1.5px] border-line bg-bubble-in px-3.5 py-2.5 text-xs leading-relaxed text-ink transition-all duration-300 sm:text-sm ${
                  revealIndex >= 6
                    ? 'translate-y-0 opacity-100'
                    : 'pointer-events-none hidden translate-y-3 opacity-0'
                }`}
              >
                Can we try it first?
                <div className="mt-1 text-right text-[10px] text-muted">10:32 AM</div>
              </div>

              {/* 7: Trial answer */}
              <div
                className={`max-w-[85%] self-end rounded-[18px] rounded-br-sm bg-bubble-out px-3.5 py-2.5 text-xs leading-relaxed text-ink transition-all duration-300 sm:text-sm ${
                  revealIndex >= 7
                    ? 'translate-y-0 opacity-100'
                    : 'pointer-events-none hidden translate-y-3 opacity-0'
                }`}
              >
                Yes, 14 days free, no card needed.
                <div className="mt-1 text-right text-[10px] text-muted">10:32 AM</div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
