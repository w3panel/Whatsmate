import type { BillingCycle } from './PricingSection';

interface ComparisonTableProps {
  billing: BillingCycle;
}

type CellVal = boolean | string;

interface RowDef {
  feature: string;
  starter: CellVal;
  growth: CellVal;
  scale: CellVal;
}

const ROWS: RowDef[] = [
  { feature: 'Agents included', starter: '3', growth: '10', scale: 'Unlimited' },
  { feature: 'Shared real-time inbox', starter: true, growth: true, scale: true },
  { feature: 'Canned /shortcut replies', starter: true, growth: true, scale: true },
  { feature: '24-hour window tracking', starter: true, growth: true, scale: true },
  { feature: 'Templates & bulk campaigns', starter: false, growth: true, scale: true },
  { feature: 'CSV upload & retry queue', starter: false, growth: true, scale: true },
  { feature: 'Chatbot & keyword rules', starter: false, growth: true, scale: true },
  { feature: 'Visual flow builder & API nodes', starter: false, growth: true, scale: true },
  { feature: 'AI responses (BYO key)', starter: false, growth: true, scale: true },
  { feature: 'WhatsApp Flows & catalog sync', starter: false, growth: true, scale: true },
  { feature: 'Voice calls & visual IVR', starter: false, growth: false, scale: true },
  { feature: 'Call recording (S3)', starter: false, growth: false, scale: true },
  { feature: 'SSO (Google, MS, GitHub, OIDC)', starter: false, growth: false, scale: true },
  { feature: 'Custom RBAC roles', starter: false, growth: false, scale: true },
  { feature: 'White-label branding', starter: false, growth: false, scale: true },
  { feature: 'Audit logs & Meta insights', starter: true, growth: true, scale: true },
  { feature: 'REST API & signed webhooks', starter: true, growth: true, scale: true },
];

function formatPrice(monthly: number, yearly: number, billing: BillingCycle) {
  const val = billing === 'monthly' ? monthly : yearly;
  return '₹' + val.toLocaleString('en-IN') + '/mo';
}

function Cell({ value }: { value: CellVal }) {
  if (value === true) {
    return (
      <span className="font-bold text-bar-green dark:text-[#7CE0BE]" aria-label="Included">
        ✓
      </span>
    );
  }
  if (value === false) {
    return (
      <span className="text-line" aria-label="Not included">
        —
      </span>
    );
  }
  return <span className="font-semibold text-ink">{value}</span>;
}

export default function ComparisonTable({ billing }: ComparisonTableProps) {
  return (
    <section id="compare" className="mx-auto max-w-[1000px] px-5 py-14 sm:px-8 lg:px-12">
      <h2 className="mb-8 text-center font-head text-[clamp(1.6rem,3.2vw,2.25rem)] font-extrabold text-ink">
        Compare plans
      </h2>

      <div className="overflow-x-auto rounded-[24px] border-[1.5px] border-line bg-card">
        <table className="w-full min-w-[620px] border-collapse text-sm" aria-label="Plan comparison">
          <thead>
            <tr className="border-b-[1.5px] border-line">
              <th className="px-5 py-4 text-left font-head text-base font-extrabold text-ink">
                Feature
              </th>
              <th className="px-5 py-4 text-center font-head text-base font-extrabold text-ink">
                Starter
              </th>
              <th className="px-5 py-4 text-center font-head text-base font-extrabold text-ink">
                Growth
              </th>
              <th className="px-5 py-4 text-center font-head text-base font-extrabold text-ink">
                Scale
              </th>
            </tr>
          </thead>
          <tbody>
            <tr className="border-b-[1.5px] border-line bg-bg/40">
              <td className="px-5 py-4 font-semibold text-muted">
                Demo price ({billing})
              </td>
              <td className="px-5 py-4 text-center font-head text-base font-extrabold text-accent">
                {formatPrice(999, 799, billing)}
              </td>
              <td className="px-5 py-4 text-center font-head text-base font-extrabold text-accent">
                {formatPrice(2999, 2399, billing)}
              </td>
              <td className="px-5 py-4 text-center font-head text-base font-extrabold text-accent">
                {formatPrice(7999, 6399, billing)}
              </td>
            </tr>
            {ROWS.map((row, idx) => (
              <tr
                key={row.feature}
                className={idx < ROWS.length - 1 ? 'border-b border-line' : ''}
              >
                <td className="px-5 py-3.5 font-medium text-ink">{row.feature}</td>
                <td className="px-5 py-3.5 text-center">
                  <Cell value={row.starter} />
                </td>
                <td className="px-5 py-3.5 text-center">
                  <Cell value={row.growth} />
                </td>
                <td className="px-5 py-3.5 text-center">
                  <Cell value={row.scale} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <p className="mt-3 text-center text-[11px] font-medium uppercase tracking-[0.08em] text-muted">
        Demo placeholder — prices are illustrative
      </p>
    </section>
  );
}
