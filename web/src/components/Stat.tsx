import type { LucideIcon } from 'lucide-react'

interface StatProps {
  label: string
  value: string
  hint: string
  icon: LucideIcon
}

export default function Stat({ label, value, hint, icon: Icon }: StatProps) {
  return (
    <div className="min-w-0 rounded-2xl bg-white/[0.035] p-4 transition-all duration-500 hover:-translate-y-0.5 hover:bg-white/[0.055] sm:p-5">
      <div className="flex items-center justify-between">
        <p className="text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
          {label}
        </p>
        <Icon size={16} strokeWidth={1.75} className="text-[#71717a]" />
      </div>
      <p className="mt-3 font-mono text-xl sm:text-3xl font-medium tracking-tight text-[#ededed]">{value}</p>
      <p className="mt-1.5 text-[13px] text-[#a1a1aa]">{hint}</p>
    </div>
  )
}
