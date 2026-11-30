'use client';

import Link from 'next/link';
import { useState } from 'react';

const APP_BASE_URL = (
  process.env.NEXT_PUBLIC_WHATSMATE_APP_URL || 'http://localhost:8080'
).replace(/\/$/, '');

export default function Header() {
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <header
      className="fixed top-0 left-0 right-0 z-50 border-b-[1.5px] border-line bg-bg/85 backdrop-blur-md"
      role="banner"
    >
      <div className="mx-auto flex h-16 max-w-[1200px] items-center justify-between px-5 sm:px-8 lg:px-12">
        <Link
          href="/"
          className="flex items-center gap-2.5 font-head text-xl font-extrabold tracking-tight text-ink"
          aria-label="WhatsMate home"
        >
          <span
            className="relative flex h-8 w-8 items-center justify-center rounded-[10px] bg-bar-green text-white"
            aria-hidden="true"
          >
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none">
              <path
                d="M5 19l1.4-4.1A7.5 7.5 0 1119.5 11.5 7.5 7.5 0 019.2 18.4L5 19z"
                fill="currentColor"
                opacity="0.95"
              />
            </svg>
            <span className="absolute -right-1 -top-1 h-3 w-3 rounded-full border-2 border-bg bg-accent" />
          </span>
          <span>WhatsMate</span>
        </Link>

        <nav className="hidden items-center gap-6 md:flex" aria-label="Primary navigation">
          <a
            href="#features"
            className="text-sm font-medium text-muted transition-colors hover:text-ink"
          >
            Features
          </a>
          <a
            href="#pricing"
            className="text-sm font-medium text-muted transition-colors hover:text-ink"
          >
            Pricing
          </a>
          <a
            href="#cta"
            className="rounded-full border-[1.5px] border-line px-4 py-2 text-sm font-semibold text-ink transition-colors hover:border-accent hover:text-accent"
          >
            Book a demo
          </a>
          <a
            href={`${APP_BASE_URL}/login`}
            className="rounded-full bg-bar-green px-5 py-2 text-sm font-semibold text-white transition-opacity hover:opacity-90"
          >
            Login
          </a>
        </nav>

        <button
          type="button"
          className="flex h-10 w-10 items-center justify-center rounded-full border-[1.5px] border-line text-ink md:hidden"
          aria-label={menuOpen ? 'Close navigation menu' : 'Open navigation menu'}
          aria-expanded={menuOpen}
          onClick={() => setMenuOpen((prev) => !prev)}
        >
          {menuOpen ? (
            <svg width="18" height="18" viewBox="0 0 24 24" stroke="currentColor" strokeWidth="2" fill="none" aria-hidden="true">
              <path d="M6 6l12 12M18 6L6 18" strokeLinecap="round" />
            </svg>
          ) : (
            <svg width="18" height="18" viewBox="0 0 24 24" stroke="currentColor" strokeWidth="2" fill="none" aria-hidden="true">
              <path d="M4 7h16M4 12h16M4 17h16" strokeLinecap="round" />
            </svg>
          )}
        </button>
      </div>

      {menuOpen && (
        <nav
          className="border-t-[1.5px] border-line bg-bg px-5 py-4 md:hidden"
          aria-label="Mobile navigation"
        >
          <div className="flex flex-col gap-3">
            <a
              href="#features"
              onClick={() => setMenuOpen(false)}
              className="rounded-[14px] px-3 py-2 text-base font-medium text-ink hover:bg-card"
            >
              Features
            </a>
            <a
              href="#pricing"
              onClick={() => setMenuOpen(false)}
              className="rounded-[14px] px-3 py-2 text-base font-medium text-ink hover:bg-card"
            >
              Pricing
            </a>
            <a
              href="#cta"
              onClick={() => setMenuOpen(false)}
              className="inline-flex items-center justify-center rounded-full border-[1.5px] border-line bg-card px-5 py-2.5 text-sm font-semibold text-ink hover:border-accent hover:text-accent"
            >
              Book a demo
            </a>
            <a
              href={`${APP_BASE_URL}/login`}
              onClick={() => setMenuOpen(false)}
              className="inline-flex items-center justify-center rounded-full bg-bar-green px-5 py-2.5 text-sm font-semibold text-white"
            >
              Login
            </a>
          </div>
        </nav>
      )}
    </header>
  );
}
