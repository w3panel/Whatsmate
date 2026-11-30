'use client';

import { useRef, useState } from 'react';

type DemoTab = 'demo' | 'video';
type JobId = 'inbox' | 'campaigns' | 'chatbot' | 'voice' | 'flows' | 'teams';

interface JobDef {
  id: JobId;
  label: string;
  step: string;
  summary: string;
}

const JOBS: JobDef[] = [
  {
    id: 'inbox',
    label: '1. Inbox',
    step: 'Live chat & /shortcuts',
    summary: 'Incoming WhatsApp messages arrive in real time with 24-hour window status, tags, private notes, and /shortcut replies.',
  },
  {
    id: 'campaigns',
    label: '2. Campaigns',
    step: 'CSV import & delivery',
    summary: 'Upload a CSV, validate template variables and duplicates automatically, then schedule, pause, or retry failed sends.',
  },
  {
    id: 'chatbot',
    label: '3. Chatbot AI',
    step: 'Flows, APIs & AI keys',
    summary: 'Match keywords, call your backend API inside a visual flow, answer with your own AI key, or hand off to an agent.',
  },
  {
    id: 'voice',
    label: '4. Voice IVR',
    step: 'Browser calls & menus',
    summary: 'Greet callers with uploaded audio or TTS, route keypad digits, rotate across available team members, and record to S3.',
  },
  {
    id: 'flows',
    label: '5. Flows',
    step: 'Native forms & catalogs',
    summary: 'Build multi-screen WhatsApp forms with inputs, dropdowns, and date pickers, and keep Meta catalogs synced.',
  },
  {
    id: 'teams',
    label: '6. Teams',
    step: 'Roles, SSO & webhooks',
    summary: 'Assign via round-robin or load balance, enforce custom roles and SSO, inspect audit logs, and stream signed webhooks.',
  },
];

export default function Hero() {
  const [activeMode, setActiveMode] = useState<DemoTab>('demo');
  const [activeJob, setActiveJob] = useState<JobId>('inbox');
  const [inboxReplied, setInboxReplied] = useState(false);
  const [campaignPaused, setCampaignPaused] = useState(false);
  const [botStep, setBotStep] = useState<number>(1);
  const [callState, setCallState] = useState<'ringing' | 'connected' | 'hold'>('ringing');
  const [flowSubmitted, setFlowSubmitted] = useState(false);

  const videoRef = useRef<HTMLVideoElement>(null);
  const showcaseRef = useRef<HTMLDivElement>(null);

  const openVideo = () => {
    setActiveMode('video');
    showcaseRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    setTimeout(() => {
      videoRef.current?.play().catch(() => {});
    }, 150);
  };

  const currentJob = JOBS.find((j) => j.id === activeJob) ?? JOBS[0];

  return (
    <section className="mx-auto max-w-[1200px] px-5 pt-28 pb-12 sm:px-8 sm:pt-32 lg:px-12 lg:pt-36 lg:pb-16">
      <div className="grid grid-cols-1 items-center gap-10 lg:grid-cols-12 lg:gap-12">
        {/* Left copy */}
        <div className="lg:col-span-5">
          <span className="mb-4 inline-flex items-center gap-2 rounded-full border-[1.5px] border-line bg-card px-3.5 py-1 text-xs font-semibold text-bar-green dark:text-ink">
            <span className="h-2 w-2 rounded-full bg-bar-green" aria-hidden="true" />
            Multi-tenant WhatsApp Business Platform
          </span>

          <h1 className="font-head text-[clamp(2.25rem,5vw,3.65rem)] font-extrabold leading-[1.08] tracking-[-0.03em] text-ink">
            Six jobs. One WhatsApp workspace.
          </h1>

          <p className="mt-5 max-w-[480px] text-base leading-relaxed text-muted sm:text-lg">
            Shared inbox, bulk campaigns, chatbots, browser calling, forms and team controls. Everything your team does on WhatsApp, in WhatsMate.
          </p>

          <div className="mt-7 flex flex-wrap items-center gap-3">
            <a
              href="#features"
              className="inline-flex items-center justify-center rounded-full bg-accent px-6 py-3 text-sm font-semibold text-white transition-transform hover:-translate-y-0.5"
            >
              See what it does
            </a>
            <a
              href="#pricing"
              className="inline-flex items-center justify-center rounded-full border-[1.5px] border-line bg-card px-6 py-3 text-sm font-semibold text-ink transition-colors hover:border-accent hover:text-accent"
            >
              See pricing
            </a>
            <button
              type="button"
              onClick={openVideo}
              className="inline-flex items-center gap-2 rounded-full border-[1.5px] border-line px-4 py-3 text-sm font-semibold text-ink transition-colors hover:border-bar-green hover:text-bar-green"
            >
              <span
                className="flex h-5 w-5 items-center justify-center rounded-full bg-bar-green text-[10px] text-white"
                aria-hidden="true"
              >
                ▶
              </span>
              Watch 1-min video
            </button>
          </div>
        </div>

        {/* Right: Interactive Demo + Video Switcher */}
        <div ref={showcaseRef} className="lg:col-span-7">
          <div className="overflow-hidden rounded-[24px] border-[1.5px] border-line bg-card">
            {/* Top window bar */}
            <div className="flex flex-wrap items-center justify-between gap-3 border-b-[1.5px] border-line bg-bg/60 px-4 py-3 sm:px-5">
              <div className="flex items-center gap-2">
                <span className="h-2.5 w-2.5 rounded-full bg-line" aria-hidden="true" />
                <span className="h-2.5 w-2.5 rounded-full bg-line" aria-hidden="true" />
                <span className="h-2.5 w-2.5 rounded-full bg-line" aria-hidden="true" />
                <span className="ml-1.5 text-xs font-semibold text-muted">
                  WhatsMate Workspace
                </span>
              </div>

              <div
                className="inline-flex rounded-full border-[1.5px] border-line bg-card p-1"
                role="tablist"
                aria-label="Workspace preview mode"
              >
                <button
                  type="button"
                  role="tab"
                  aria-selected={activeMode === 'demo'}
                  onClick={() => setActiveMode('demo')}
                  className={`rounded-full px-3.5 py-1 text-xs font-semibold transition-colors ${
                    activeMode === 'demo'
                      ? 'bg-bar-green text-white'
                      : 'text-muted hover:text-ink'
                  }`}
                >
                  Interactive demo
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={activeMode === 'video'}
                  onClick={() => setActiveMode('video')}
                  className={`inline-flex items-center gap-1.5 rounded-full px-3.5 py-1 text-xs font-semibold transition-colors ${
                    activeMode === 'video'
                      ? 'bg-accent text-white'
                      : 'text-muted hover:text-ink'
                  }`}
                >
                  <span aria-hidden="true">▶</span> Explainer video
                </button>
              </div>
            </div>

            {activeMode === 'video' ? (
              <div className="p-3 sm:p-4">
                <div className="overflow-hidden rounded-[18px] border-[1.5px] border-line bg-[#0B1512]">
                  <video
                    ref={videoRef}
                    src="/whatsmate-explainer.mp4"
                    controls
                    playsInline
                    preload="metadata"
                    className="aspect-video w-full object-contain"
                    aria-label="WhatsMate 1-minute product explainer video"
                  >
                    Your browser does not support embedded video playback.
                  </video>
                </div>
                <div className="mt-3 flex flex-wrap items-center justify-between gap-2 px-1">
                  <p className="text-xs text-muted sm:text-sm">
                    1-minute overview: shared inbox, campaigns, chatbots, voice IVR, flows &amp; teams.
                  </p>
                  <button
                    type="button"
                    onClick={() => setActiveMode('demo')}
                    className="text-xs font-semibold text-accent hover:underline"
                  >
                    Try interactive demo →
                  </button>
                </div>
              </div>
            ) : (
              <div className="p-4 sm:p-5">
                {/* Job selector pills */}
                <div
                  className="flex flex-wrap gap-1.5 pb-1"
                  role="tablist"
                  aria-label="Choose a workspace job to preview"
                >
                  {JOBS.map((job) => {
                    const selected = activeJob === job.id;
                    return (
                      <button
                        key={job.id}
                        type="button"
                        role="tab"
                        aria-selected={selected}
                        onClick={() => setActiveJob(job.id)}
                        className={`shrink-0 rounded-full border-[1.5px] px-3 py-1.5 text-xs font-semibold transition-colors ${
                          selected
                            ? 'border-ink bg-ink text-bg'
                            : 'border-line bg-bg/70 text-muted hover:text-ink'
                        }`}
                      >
                        {job.label}
                      </button>
                    );
                  })}
                </div>

                {/* Live simulated screen */}
                <div className="mt-3 rounded-[18px] border-[1.5px] border-line bg-wallpaper/45 p-3.5 sm:p-4">
                  {/* Job 1: Inbox */}
                  {activeJob === 'inbox' && (
                    <div className="space-y-3">
                      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[14px] border-[1.5px] border-line bg-card px-3.5 py-2.5">
                        <div className="flex items-center gap-2.5">
                          <div className="flex h-8 w-8 items-center justify-center rounded-full bg-bar-green text-xs font-bold text-white">
                            AK
                          </div>
                          <div>
                            <div className="text-xs font-semibold text-ink sm:text-sm">
                              Ananya Kulkarni
                            </div>
                            <div className="text-[11px] text-muted">
                              Assigned: Riya • Tags: vip, order
                            </div>
                          </div>
                        </div>
                        <span className="rounded-full bg-bubble-out px-2.5 py-0.5 text-[11px] font-semibold text-ink">
                          24h window open
                        </span>
                      </div>

                      <div className="space-y-2 text-xs sm:text-sm">
                        <div className="max-w-[85%] rounded-[16px] rounded-bl-sm border-[1.5px] border-line bg-bubble-in px-3.5 py-2.5 text-ink">
                          Hi! Can you check order #4821? The invoice needs a GST number.
                          <div className="mt-1 text-[10px] text-muted">10:42 AM</div>
                        </div>

                        <div className="rounded-[12px] border-[1.5px] border-dashed border-line bg-card/85 px-3 py-2 text-xs text-muted">
                          <strong className="text-ink">Private note (internal only):</strong> Verified GSTIN on account — sending updated PDF.
                        </div>

                        {inboxReplied && (
                          <div className="ml-auto max-w-[85%] rounded-[16px] rounded-br-sm bg-bubble-out px-3.5 py-2.5 text-ink">
                            Hi Ananya! Updated invoice for #4821 is attached. Let me know if you need anything else.
                            <div className="mt-1 text-right text-[10px] text-muted">10:43 AM ✓✓</div>
                          </div>
                        )}
                      </div>

                      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[14px] border-[1.5px] border-line bg-card px-3 py-2">
                        <span className="text-xs text-muted">
                          {inboxReplied
                            ? 'Sent using /invoice-gst canned reply'
                            : 'Click to preview /invoice-gst shortcut'}
                        </span>
                        <button
                          type="button"
                          onClick={() => setInboxReplied((v) => !v)}
                          className="rounded-full bg-bar-green px-3.5 py-1.5 text-xs font-semibold text-white transition-opacity hover:opacity-90"
                        >
                          {inboxReplied ? 'Reset preview' : 'Send /invoice-gst'}
                        </button>
                      </div>
                    </div>
                  )}

                  {/* Job 2: Campaigns */}
                  {activeJob === 'campaigns' && (
                    <div className="space-y-3">
                      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[14px] border-[1.5px] border-line bg-card px-3.5 py-2.5">
                        <div>
                          <div className="text-xs font-semibold text-ink sm:text-sm">
                            Diwali Renewal Offer (Utility)
                          </div>
                          <div className="text-[11px] text-muted">
                            CSV validated: 1,240 valid rows • 3 duplicates skipped
                          </div>
                        </div>
                        <button
                          type="button"
                          onClick={() => setCampaignPaused((p) => !p)}
                          className="rounded-full border-[1.5px] border-line px-3 py-1 text-xs font-semibold text-ink hover:border-accent hover:text-accent"
                        >
                          {campaignPaused ? 'Resume send' : 'Pause send'}
                        </button>
                      </div>

                      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                        {[
                          { label: 'Sent', value: '1,240' },
                          { label: 'Delivered', value: '1,218' },
                          { label: 'Read', value: '964' },
                          { label: 'Failed', value: '22' },
                        ].map((m) => (
                          <div
                            key={m.label}
                            className="rounded-[14px] border-[1.5px] border-line bg-card p-3 text-center"
                          >
                            <div className="font-head text-lg font-extrabold text-ink">
                              {m.value}
                            </div>
                            <div className="text-[11px] text-muted">{m.label}</div>
                          </div>
                        ))}
                      </div>

                      <div className="rounded-[14px] border-[1.5px] border-line bg-card px-3.5 py-2.5 text-xs text-muted">
                        Status:{' '}
                        <strong className="text-ink">
                          {campaignPaused ? 'Paused by operator' : 'Processing via Redis worker queue'}
                        </strong>{' '}
                        • Named params: <code className="text-ink">{'{{customer_name}}'}</code>,{' '}
                        <code className="text-ink">{'{{plan_end}}'}</code>
                      </div>
                    </div>
                  )}

                  {/* Job 3: Chatbot & AI */}
                  {activeJob === 'chatbot' && (
                    <div className="space-y-3">
                      <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                        {[
                          { step: 1, title: '1. Keyword match', detail: 'Regex: order|track' },
                          { step: 2, title: '2. API call node', detail: 'GET /orders/{{phone}}' },
                          { step: 3, title: '3. AI or Transfer', detail: 'BYO OpenAI / Agent team' },
                        ].map((node) => {
                          const active = botStep === node.step;
                          return (
                            <button
                              key={node.step}
                              type="button"
                              onClick={() => setBotStep(node.step)}
                              className={`rounded-[14px] border-[1.5px] p-3 text-left transition-colors ${
                                active
                                  ? 'border-accent bg-card'
                                  : 'border-line bg-card/65 opacity-80 hover:opacity-100'
                              }`}
                            >
                              <div className="text-xs font-bold text-ink">{node.title}</div>
                              <div className="mt-1 text-[11px] text-muted">{node.detail}</div>
                            </button>
                          );
                        })}
                      </div>

                      <div className="rounded-[14px] border-[1.5px] border-line bg-card p-3.5 text-xs text-ink">
                        {botStep === 1 && (
                          <span>
                            <strong>Trigger:</strong> Customer writes “Where is my order?” → matches{' '}
                            <code className="rounded bg-bg px-1.5 py-0.5">contains: order</code> and enters flow.
                          </span>
                        )}
                        {botStep === 2 && (
                          <span>
                            <strong>API node:</strong> Calls your endpoint with{' '}
                            <code className="rounded bg-bg px-1.5 py-0.5">{'{{phone_number}}'}</code> and maps{' '}
                            <code className="rounded bg-bg px-1.5 py-0.5">eta = data.delivery_date</code>.
                          </span>
                        )}
                        {botStep === 3 && (
                          <span>
                            <strong>Condition branch:</strong> If delayed, transfers to <strong>Support Team</strong>; otherwise replies using your Anthropic / OpenAI / Google AI key.
                          </span>
                        )}
                      </div>
                    </div>
                  )}

                  {/* Job 4: Voice & IVR */}
                  {activeJob === 'voice' && (
                    <div className="space-y-3">
                      <div className="flex flex-wrap items-center justify-between gap-3 rounded-[14px] border-[1.5px] border-line bg-card px-4 py-3">
                        <div>
                          <div className="text-xs font-semibold text-ink sm:text-sm">
                            Incoming WhatsApp Voice Call
                          </div>
                          <div className="text-[11px] text-muted">
                            IVR path: Greeting (TTS) → Keypad “1” (Sales) → Ring rotation
                          </div>
                        </div>
                        <span className="rounded-full bg-bar-green px-3 py-1 text-[11px] font-semibold text-white">
                          {callState === 'ringing'
                            ? 'Ringing agent…'
                            : callState === 'connected'
                            ? 'Live WebRTC audio'
                            : 'On hold (music)'}
                        </span>
                      </div>

                      <div className="flex flex-wrap gap-2">
                        <button
                          type="button"
                          onClick={() => setCallState('connected')}
                          className="rounded-full bg-bar-green px-4 py-1.5 text-xs font-semibold text-white"
                        >
                          Answer in browser
                        </button>
                        <button
                          type="button"
                          onClick={() => setCallState('hold')}
                          className="rounded-full border-[1.5px] border-line bg-card px-4 py-1.5 text-xs font-semibold text-ink"
                        >
                          Hold music
                        </button>
                        <button
                          type="button"
                          onClick={() => setCallState('ringing')}
                          className="rounded-full border-[1.5px] border-line bg-card px-4 py-1.5 text-xs font-semibold text-muted"
                        >
                          Reset
                        </button>
                      </div>

                      <div className="rounded-[14px] border-[1.5px] border-line bg-card px-3.5 py-2.5 text-xs text-muted">
                        No desk phone needed. Recorded calls save as OGG/Opus directly to your S3 bucket.
                      </div>
                    </div>
                  )}

                  {/* Job 5: Flows & Catalogs */}
                  {activeJob === 'flows' && (
                    <div className="space-y-3">
                      <div className="rounded-[14px] border-[1.5px] border-line bg-card p-3.5">
                        <div className="flex items-center justify-between">
                          <span className="text-xs font-bold text-ink sm:text-sm">
                            Native WhatsApp Flow: Book Service Slot
                          </span>
                          <span className="rounded-full border-[1.5px] border-line px-2.5 py-0.5 text-[10px] font-semibold text-muted">
                            Published
                          </span>
                        </div>
                        <div className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
                          <div className="rounded-[10px] border-[1.5px] border-line bg-bg/60 px-3 py-2 text-xs text-ink">
                            Date picker: <strong>Dec 04, 2026</strong>
                          </div>
                          <div className="rounded-[10px] border-[1.5px] border-line bg-bg/60 px-3 py-2 text-xs text-ink">
                            Dropdown: <strong>Morning (10–12)</strong>
                          </div>
                        </div>
                        <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
                          <span className="text-[11px] text-muted">
                            Catalog sync: 48 products mirrored from Meta Commerce Manager
                          </span>
                          <button
                            type="button"
                            onClick={() => setFlowSubmitted((s) => !s)}
                            className="rounded-full bg-accent px-3.5 py-1.5 text-xs font-semibold text-white"
                          >
                            {flowSubmitted ? 'Submission merged ✓' : 'Simulate submit'}
                          </button>
                        </div>
                      </div>
                    </div>
                  )}

                  {/* Job 6: Teams & Insight */}
                  {activeJob === 'teams' && (
                    <div className="space-y-2.5">
                      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                        <div className="rounded-[14px] border-[1.5px] border-line bg-card p-3">
                          <div className="text-xs font-bold text-ink">Team Routing</div>
                          <div className="mt-1 text-[11px] text-muted">
                            Support • Strategy: <strong>Load-balanced</strong> • 6 active agents
                          </div>
                        </div>
                        <div className="rounded-[14px] border-[1.5px] border-line bg-card p-3">
                          <div className="text-xs font-bold text-ink">Security &amp; Branding</div>
                          <div className="mt-1 text-[11px] text-muted">
                            Google / OIDC SSO • Custom RBAC • White-label
                          </div>
                        </div>
                      </div>
                      <div className="rounded-[14px] border-[1.5px] border-line bg-card px-3.5 py-2.5 text-xs text-muted">
                        Audit log: <strong className="text-ink">Riya</strong> updated role{' '}
                        <code className="text-ink">Support Lead</code> • Webhook{' '}
                        <code className="text-ink">transfer.assigned</code> signed with SHA-256
                      </div>
                    </div>
                  )}
                </div>

                {/* Bottom explanation bar */}
                <div className="mt-3 flex flex-wrap items-center justify-between gap-2 px-1">
                  <p className="text-xs text-muted">
                    <strong className="text-ink">{currentJob.step}:</strong> {currentJob.summary}
                  </p>
                </div>
              </div>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}
