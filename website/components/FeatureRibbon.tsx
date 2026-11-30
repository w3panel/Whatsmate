'use client';

import { useEffect, useRef } from 'react';

const ROW_1 = [
  'Real-time inbox',
  'Bulk campaigns',
  'AI chatbots',
  'WhatsApp voice calls',
  'IVR builder',
  'Template management',
  'Keyword auto-replies',
  'CSV validation',
  'Conversation flows',
  'Multi-tenant',
  'Granular roles',
  'White-label branding',
];

const ROW_2 = [
  'SSO & OIDC',
  'Audit logs',
  'WhatsApp Flows',
  'Product catalogs',
  'Canned /shortcuts',
  'Signed webhooks',
  'REST API',
  'Agent analytics',
  'Call recording',
  'Team ring rotation',
  'Meta insights',
  'Custom header actions',
];

export default function FeatureRibbon() {
  const sectionRef = useRef<HTMLElement>(null);
  const row1Ref = useRef<HTMLDivElement>(null);
  const row2Ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const prefersReduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (prefersReduced) return;

    let rafId: number | null = null;

    const update = () => {
      rafId = null;
      const section = sectionRef.current;
      const r1 = row1Ref.current;
      const r2 = row2Ref.current;
      if (!section || !r1 || !r2) return;

      const rect = section.getBoundingClientRect();
      const vh = window.innerHeight;
      const progress = Math.max(0, Math.min(1, 1 - rect.bottom / (vh + rect.height)));
      const shift = progress * 240;

      r1.style.transform = `translate3d(${-shift}px, 0, 0)`;
      r2.style.transform = `translate3d(${shift - 180}px, 0, 0)`;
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

  return (
    <section
      ref={sectionRef}
      className="overflow-hidden py-8 sm:py-12"
      aria-label="WhatsMate capabilities ribbon"
    >
      <div className="flex flex-col gap-3">
        <div ref={row1Ref} className="flex w-max gap-3 will-change-transform">
          {[...ROW_1, ...ROW_1].map((item, idx) => (
            <span
              key={`r1-${idx}`}
              className="inline-flex shrink-0 items-center rounded-full border-[1.5px] border-line bg-card px-4 py-1.5 text-xs font-medium text-ink sm:text-sm"
            >
              {item}
            </span>
          ))}
        </div>
        <div
          ref={row2Ref}
          className="flex w-max gap-3 will-change-transform"
          style={{ transform: 'translate3d(-180px, 0, 0)' }}
        >
          {[...ROW_2, ...ROW_2].map((item, idx) => (
            <span
              key={`r2-${idx}`}
              className="inline-flex shrink-0 items-center rounded-full border-[1.5px] border-line bg-card px-4 py-1.5 text-xs font-medium text-ink sm:text-sm"
            >
              {item}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}
