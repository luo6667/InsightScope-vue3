export const buttonBase = 'inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition-all duration-150 disabled:opacity-40 disabled:pointer-events-none active:scale-[0.98] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-500'

export const buttonVariants = {
  primary: 'bg-accent-500 text-accent-950 hover:bg-accent-400 shadow-[0_1px_0_rgba(255,255,255,0.15)_inset,0_4px_14px_-4px_rgba(245,158,11,0.45)]',
  outline: 'border border-ink-700 text-ink-300 hover:bg-ink-850 hover:text-ink-100',
  ghost: 'text-ink-400 hover:bg-ink-850 hover:text-ink-100',
  danger: 'border border-red-300 text-red-600 hover:bg-red-50 dark:border-red-800/70 dark:text-red-300 dark:hover:bg-red-950/50',
}

export const buttonSizes = { sm: 'h-8 px-3 text-xs', md: 'h-9 px-4 text-sm' }
export const buttonLinkSizes = { sm: 'min-h-8 px-3 py-1 text-xs', md: 'min-h-9 px-4 py-1.5 text-sm' }
export const buttonLinkLayout = 'min-w-0 max-w-full wrap-anywhere whitespace-normal no-underline'
