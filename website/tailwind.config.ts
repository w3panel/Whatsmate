import type { Config } from 'tailwindcss';

const config: Config = {
  content: ['./app/**/*.{ts,tsx}', './components/**/*.{ts,tsx}'],
  darkMode: 'media',
  theme: {
    extend: {
      colors: {
        bg:         'rgb(var(--bg) / <alpha-value>)',
        ink:        'rgb(var(--ink) / <alpha-value>)',
        muted:      'rgb(var(--muted) / <alpha-value>)',
        line:       'rgb(var(--line) / <alpha-value>)',
        card:       'rgb(var(--card) / <alpha-value>)',
        accent:     'rgb(var(--accent) / <alpha-value>)',
        'bar-green':'rgb(var(--bar-green) / <alpha-value>)',
        wallpaper:  'rgb(var(--wallpaper) / <alpha-value>)',
        'bubble-out':'rgb(var(--bubble-out) / <alpha-value>)',
        'bubble-in': 'rgb(var(--bubble-in) / <alpha-value>)',
      },
      fontFamily: {
        head: ['"Bricolage Grotesque"', '"Instrument Sans"', 'Inter', 'system-ui', 'sans-serif'],
        body: ['Figtree', 'Inter', '"Segoe UI"', 'system-ui', 'sans-serif'],
      },
      borderRadius: {
        'card-sm': '18px',
        'card-md': '24px',
        'card-lg': '28px',
      },
    },
  },
  plugins: [],
};

export default config;
