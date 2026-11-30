'use client';

import { useEffect } from 'react';

const APP_BASE_URL = (
  process.env.NEXT_PUBLIC_WHATSMATE_APP_URL || 'http://localhost:8080'
).replace(/\/$/, '');

export default function LoginRedirectPage() {
  useEffect(() => {
    window.location.replace(`${APP_BASE_URL}/login`);
  }, []);

  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-bg px-5 text-center text-ink">
      <div className="max-w-[420px] rounded-[24px] border-[1.5px] border-line bg-card p-6">
        <h1 className="font-head text-xl font-extrabold">Opening WhatsMate Login…</h1>
        <p className="mt-2 text-sm text-muted">
          Redirecting you to the WhatsMate workspace at{' '}
          <code className="text-ink">{APP_BASE_URL}/login</code>.
        </p>
        <a
          href={`${APP_BASE_URL}/login`}
          className="mt-5 inline-flex items-center justify-center rounded-full bg-bar-green px-6 py-2.5 text-sm font-semibold text-white"
        >
          Continue to Login
        </a>
      </div>
    </main>
  );
}
