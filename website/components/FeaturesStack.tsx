'use client';

import { useEffect, useRef, useState } from 'react';

interface FeatureCardData {
  id: string;
  planTag: string;
  title: string;
  description: string;
  chips: string[];
  bgClass: string;
  tagClass: string;
}

const FEATURE_CARDS: FeatureCardData[] = [
  {
    id: 'inbox',
    planTag: 'All plans',
    title: 'Inbox',
    description:
      'A shared, real-time WhatsApp inbox where every conversation, assignment, and reply lives in one place.',
    chips: [
      'Real-time messaging',
      'Text, replies & threads',
      'Media sharing',
      'Emoji reactions',
      'Buttons, lists & flows',
      '24-hour window tracking',
      'Agent assignment',
      'Colour tags',
      'Private notes',
      '/shortcut canned replies',
      'Custom header actions',
    ],
    bgClass: 'bg-[#EDF5F0] dark:bg-[#111F1A]',
    tagClass: 'bg-bar-green/15 text-bar-green dark:bg-bar-green/35 dark:text-[#7CE0BE]',
  },
  {
    id: 'templates',
    planTag: 'Growth & Scale',
    title: 'Templates & bulk campaigns',
    description:
      'Create Meta-approved templates and deliver campaigns at scale with CSV validation, scheduling, and failed-message retries.',
    chips: [
      'Marketing templates',
      'Utility templates',
      'Authentication templates',
      'Media & text headers',
      'Named parameters',
      'CSV upload & validation',
      'Duplicate detection',
      'Campaign scheduling',
      'Pause / resume / cancel',
      'Per-recipient status',
      'Failed-message retries',
    ],
    bgClass: 'bg-[#EDF0F8] dark:bg-[#121720]',
    tagClass: 'bg-accent/15 text-accent',
  },
  {
    id: 'chatbot',
    planTag: 'Growth & Scale',
    title: 'Chatbots & AI',
    description:
      'From keyword rules to visual flows with API calls, conditional branches, and your own AI keys.',
    chips: [
      'Greeting & fallback',
      'Business hours',
      'Exact / contains / starts / regex',
      'Visual flow builder',
      'API call nodes',
      'Condition nodes',
      'Transfer to agent',
      'OpenAI keys',
      'Anthropic keys',
      'Google AI keys',
      'Knowledge bases',
    ],
    bgClass: 'bg-[#F4F0F8] dark:bg-[#18131F]',
    tagClass: 'bg-[#7C3AED]/15 text-[#7C3AED] dark:text-[#C4A5FF]',
  },
  {
    id: 'voice',
    planTag: 'Scale',
    title: 'Voice calls & IVR',
    description:
      'Take and place browser-based WhatsApp calls with a visual IVR builder, hold music, and call recording.',
    chips: [
      'Browser-based WhatsApp calls',
      'Visual IVR builder',
      'Uploaded audio greetings',
      'Text-to-speech greetings',
      'Keypad menus',
      'Multi-digit input',
      'Team ring rotation',
      'Hold & resume',
      'Call recording',
    ],
    bgClass: 'bg-[#FFF5ED] dark:bg-[#1C1710]',
    tagClass: 'bg-[#D46800]/15 text-[#B45309] dark:text-[#FBBF77]',
  },
  {
    id: 'flows',
    planTag: 'Growth & Scale',
    title: 'WhatsApp Flows & catalogs',
    description:
      'Build native multi-screen WhatsApp forms and sync product catalogs directly from Meta Commerce Manager.',
    chips: [
      'Visual form builder',
      'Text & number inputs',
      'Dropdowns',
      'Date pickers',
      'Radio & checkbox',
      'Draft / publish lifecycle',
      'Catalog sync',
      'Product management (no product messages)',
    ],
    bgClass: 'bg-[#EDF8F5] dark:bg-[#101D19]',
    tagClass: 'bg-bar-green/15 text-bar-green dark:bg-bar-green/35 dark:text-[#7CE0BE]',
  },
  {
    id: 'teams',
    planTag: 'All plans',
    title: 'Teams, security & insight',
    description:
      'Custom roles, smart team routing, multi-provider SSO, audit trails, dashboards, webhooks, and white-label branding.',
    chips: [
      'Admin / Manager / Agent',
      'Custom roles',
      'Round-robin teams',
      'Load-balanced teams',
      'Google / Microsoft SSO',
      'GitHub / Facebook / OIDC SSO',
      'Audit logs',
      'Custom dashboards',
      'Meta insights',
      'REST API',
      'Signed webhooks',
      'White-label branding',
    ],
    bgClass: 'bg-[#F5F2ED] dark:bg-[#191610]',
    tagClass: 'bg-[#8B6F3A]/15 text-[#7A5F2E] dark:text-[#E2C992]',
  },
];

const STICKY_TOPS = [84, 102, 120, 138, 156, 174];

export default function FeaturesStack() {
  const cardRefs = useRef<(HTMLDivElement | null)[]>([]);
  const [visibleCards, setVisibleCards] = useState<Record<number, boolean>>({});
  const [reducedMotion, setReducedMotion] = useState(false);

  useEffect(() => {
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
    setReducedMotion(mq.matches);
    if (mq.matches) {
      const all: Record<number, boolean> = {};
      FEATURE_CARDS.forEach((_, i) => (all[i] = true));
      setVisibleCards(all);
      return;
    }

    const observer = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) {
            const idx = Number((entry.target as HTMLElement).dataset.index);
            setVisibleCards((prev) => ({ ...prev, [idx]: true }));
            observer.unobserve(entry.target);
          }
        });
      },
      { threshold: 0.2 }
    );

    cardRefs.current.forEach((el) => {
      if (el) observer.observe(el);
    });

    let rafId: number | null = null;
    const updateScale = () => {
      rafId = null;
      const vh = window.innerHeight;
      cardRefs.current.forEach((card, i) => {
        if (!card) return;
        const nextCard = cardRefs.current[i + 1];
        if (!nextCard) {
          card.style.transform = 'scale(1)';
          return;
        }
        const rect = card.getBoundingClientRect();
        const nextRect = nextCard.getBoundingClientRect();
        if (nextRect.top < vh * 0.92 && rect.height > 0) {
          const overlap = Math.max(
            0,
            Math.min(1, 1 - (nextRect.top - rect.top) / rect.height)
          );
          const scale = 1 - overlap * 0.05;
          card.style.transform = `scale(${scale.toFixed(4)})`;
        } else {
          card.style.transform = 'scale(1)';
        }
      });
    };

    const onScroll = () => {
      if (rafId !== null) return;
      rafId = requestAnimationFrame(updateScale);
    };

    window.addEventListener('scroll', onScroll, { passive: true });
    updateScale();

    return () => {
      observer.disconnect();
      window.removeEventListener('scroll', onScroll);
      if (rafId !== null) cancelAnimationFrame(rafId);
    };
  }, []);

  return (
    <section id="features" className="mx-auto max-w-[1000px] px-5 py-16 sm:px-8 lg:px-12 lg:py-24">
      <h2 className="mb-12 text-center font-head text-[clamp(1.8rem,4vw,2.8rem)] font-extrabold tracking-tight text-ink sm:mb-16">
        Everything behind the chat
      </h2>

      <div className="relative space-y-8">
        {FEATURE_CARDS.map((card, i) => {
          const revealed = visibleCards[i];
          return (
            <div
              key={card.id}
              ref={(el) => {
                cardRefs.current[i] = el;
              }}
              data-index={i}
              style={
                reducedMotion
                  ? undefined
                  : { top: `${STICKY_TOPS[i]}px` }
              }
              className={`rounded-[28px] border-[1.5px] border-line p-6 transition-transform duration-300 will-change-transform sm:p-9 ${
                reducedMotion ? 'relative' : 'sticky'
              } ${card.bgClass}`}
            >
              <span
                className={`mb-4 inline-block rounded-full px-3 py-1 text-[11px] font-semibold uppercase tracking-[0.08em] ${card.tagClass}`}
              >
                {card.planTag}
              </span>

              <h3 className="font-head text-2xl font-extrabold text-ink sm:text-3xl">
                {card.title}
              </h3>

              <p className="mt-2.5 max-w-[560px] text-sm leading-relaxed text-muted sm:text-base">
                {card.description}
              </p>

              <div className="mt-6 flex flex-wrap gap-2">
                {card.chips.map((chip, chipIdx) => (
                  <span
                    key={chip}
                    style={
                      reducedMotion
                        ? undefined
                        : { animationDelay: `${chipIdx * 55}ms` }
                    }
                    className={`inline-flex items-center rounded-full border-[1.5px] border-line bg-card px-3.5 py-1.5 text-xs font-medium text-ink sm:text-[13px] ${
                      revealed ? 'chip-visible' : 'chip-hidden'
                    }`}
                  >
                    {chip}
                  </span>
                ))}
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
