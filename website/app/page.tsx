'use client';

import { useState } from 'react';
import Header from '@/components/Header';
import Hero from '@/components/Hero';
import FeatureRibbon from '@/components/FeatureRibbon';
import ExplainerVideo from '@/components/ExplainerVideo';
import FeaturesStack from '@/components/FeaturesStack';
import PricingSection, { type BillingCycle } from '@/components/PricingSection';
import TextReveal from '@/components/TextReveal';
import ComparisonTable from '@/components/ComparisonTable';
import FaqSection from '@/components/FaqSection';
import ClosingCta from '@/components/ClosingCta';

export default function HomePage() {
  const [billing, setBilling] = useState<BillingCycle>('monthly');

  return (
    <div className="min-h-screen bg-bg text-ink">
      <Header />
      <main>
        <Hero />
        <FeatureRibbon />
        <ExplainerVideo />
        <FeaturesStack />
        <PricingSection billing={billing} onBillingChange={setBilling} />
        <TextReveal />
        <ComparisonTable billing={billing} />
        <FaqSection />
        <ClosingCta />
      </main>
    </div>
  );
}
