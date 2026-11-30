'use client';

export default function ExplainerVideo() {
  return (
    <section
      id="explainer-video"
      className="mx-auto max-w-[1000px] px-5 py-10 sm:px-8 lg:px-12 lg:py-14"
      aria-label="WhatsMate product explainer video"
    >
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <span className="text-xs font-semibold uppercase tracking-[0.08em] text-accent">
            1-minute walkthrough
          </span>
          <h2 className="mt-1 font-head text-2xl font-extrabold tracking-tight text-ink sm:text-3xl">
            See how WhatsMate works
          </h2>
        </div>
        <p className="max-w-[380px] text-sm text-muted">
          Watch the complete flow from an incoming WhatsApp message to chatbots, campaigns, voice IVR, and team routing.
        </p>
      </div>

      <div className="overflow-hidden rounded-[24px] border-[1.5px] border-line bg-card p-2.5 sm:p-3">
        <div className="overflow-hidden rounded-[18px] border-[1.5px] border-line bg-[#0B1512]">
          <video
            src="/whatsmate-explainer.mp4"
            controls
            playsInline
            preload="metadata"
            className="aspect-video w-full object-contain"
            aria-label="WhatsMate explainer video"
          >
            Your browser does not support HTML5 video.
          </video>
        </div>
      </div>
    </section>
  );
}
