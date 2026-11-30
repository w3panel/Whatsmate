'use client';

import { useEffect, useRef, useState } from 'react';

const SENTENCE =
  'Every plan includes real-time messaging, contact management, role-based access, audit logs, the REST API, signed webhooks, and a 14-day free trial — no card required.';

const WORDS = SENTENCE.split(' ');

export default function TextReveal() {
  const sectionRef = useRef<HTMLElement>(null);
  const [revealedCount, setRevealedCount] = useState(0);
  const [reducedMotion, setReducedMotion] = useState(false);

  useEffect(() => {
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
    setReducedMotion(mq.matches);
    if (mq.matches) {
      setRevealedCount(WORDS.length);
      return;
    }

    let rafId: number | null = null;

    const update = () => {
      rafId = null;
      const el = sectionRef.current;
      if (!el) return;

      const rect = el.getBoundingClientRect();
      const vh = window.innerHeight;
      const progress = Math.max(
        0,
        Math.min(1, 1 - (rect.bottom - vh * 0.45) / (rect.height + vh * 0.15))
      );
      setRevealedCount(Math.round(progress * WORDS.length));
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
      className="mx-auto flex min-h-[55vh] max-w-[880px] items-center px-5 py-16 text-center sm:px-8 lg:py-24"
      aria-label="Included in every plan"
    >
      <p className="font-head text-[clamp(1.45rem,3.8vw,2.5rem)] font-extrabold leading-[1.35] tracking-[-0.02em]">
        {WORDS.map((word, idx) => {
          const isLit = reducedMotion || idx < revealedCount;
          return (
            <span key={`${word}-${idx}`}>
              <span
                className={`transition-colors duration-200 ${
                  isLit ? 'text-ink' : 'text-line'
                }`}
              >
                {word}
              </span>
              {idx < WORDS.length - 1 ? ' ' : ''}
            </span>
          );
        })}
      </p>
    </section>
  );
}
