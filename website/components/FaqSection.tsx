const FAQS = [
  {
    q: 'What is the 24-hour messaging window?',
    a: 'WhatsApp opens a 24-hour free-form service window each time a customer messages you. While it’s open you can send text, media, interactive buttons, and flows. Once it closes, you re-open the chat using a pre-approved Meta template — a WhatsApp Platform rule that WhatsMate tracks automatically per contact.',
  },
  {
    q: 'Do I need to bring my own AI key?',
    a: 'Yes. You plug in your own OpenAI, Anthropic, or Google AI API key per organization. You choose the model and pay your AI provider directly with zero markup from WhatsMate.',
  },
  {
    q: 'Does WhatsMate charge per message?',
    a: 'No. WhatsMate plans are flat workspace fees. Meta’s standard WhatsApp Business API conversation charges still apply directly on your Meta account, with no extra per-message fee from us.',
  },
  {
    q: 'Can I white-label the platform?',
    a: 'Yes, on the Scale plan. Customize the app name, tagline, logo, favicon, light and dark brand colors, and hide “Powered by” via config.toml or environment variables.',
  },
  {
    q: 'Can I change plans later?',
    a: 'Anytime. Upgrades take effect immediately so your team unlocks new features right away, and downgrades apply at the end of your current billing cycle.',
  },
];

export default function FaqSection() {
  return (
    <section id="faq" className="mx-auto max-w-[760px] px-5 py-14 sm:px-8">
      <h2 className="mb-8 text-center font-head text-[clamp(1.6rem,3.2vw,2.25rem)] font-extrabold text-ink">
        Questions &amp; answers
      </h2>

      <div className="space-y-3">
        {FAQS.map((item) => (
          <details
            key={item.q}
            className="group overflow-hidden rounded-[18px] border-[1.5px] border-line bg-card"
          >
            <summary className="flex cursor-pointer list-none items-center justify-between gap-4 px-5 py-4 font-semibold text-ink select-none [&::-webkit-details-marker]:hidden">
              <span className="text-sm sm:text-base">{item.q}</span>
              <span
                className="shrink-0 text-xl font-medium text-muted transition-transform duration-200 group-open:rotate-45"
                aria-hidden="true"
              >
                +
              </span>
            </summary>
            <div className="px-5 pb-4 text-sm leading-relaxed text-muted">
              {item.a}
            </div>
          </details>
        ))}
      </div>
    </section>
  );
}
