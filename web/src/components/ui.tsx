import React from 'react';

export interface CardProps extends Omit<React.HTMLAttributes<HTMLElement>, 'onSubmit'> {
  as?: 'div' | 'section' | 'form';
  onSubmit?: React.FormEventHandler<HTMLElement>;
}

export function Card({ as = 'div', className = '', children, ...props }: CardProps) {
  const Component = as as React.ElementType;
  return (
    <Component
      className={`rounded-3xl bg-surface border border-slate-200 dark:border-slate-800 p-5 ${className}`.trim()}
      {...props}
    >
      {children}
    </Component>
  );
}

export type ButtonVariant = 'primary' | 'secondary' | 'neutral' | 'danger' | 'ghost';
export type ButtonSize = 'sm' | 'md';

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
}

const BUTTON_VARIANTS: Record<ButtonVariant, string> = {
  primary: 'bg-accent hover:bg-accent-hover text-white',
  secondary: 'bg-slate-900 dark:bg-accent hover:opacity-95 text-white',
  neutral:
    'bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200',
  danger:
    'bg-rose-50 dark:bg-rose-950/50 hover:bg-rose-100 dark:hover:bg-rose-900/60 text-rose-700 dark:text-rose-400',
  ghost: 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800',
};

const BUTTON_SIZES: Record<ButtonSize, string> = {
  sm: 'min-h-10 sm:min-h-9 px-3 text-xs',
  md: 'min-h-11 px-4 text-xs sm:text-sm',
};

export function Button({
  variant = 'primary',
  size = 'md',
  type = 'button',
  className = '',
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      className={`inline-flex items-center justify-center gap-1.5 rounded-xl font-semibold transition cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed ${BUTTON_VARIANTS[variant]} ${BUTTON_SIZES[size]} ${className}`.trim()}
      {...props}
    />
  );
}

export interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {}

export const Input = React.forwardRef<HTMLInputElement, InputProps>(function Input(
  { className = '', ...props },
  ref,
) {
  return (
    <input
      ref={ref}
      className={`w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-ink placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-600 ${className}`.trim()}
      {...props}
    />
  );
});

export interface SelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {}

export const Select = React.forwardRef<HTMLSelectElement, SelectProps>(function Select(
  { className = '', ...props },
  ref,
) {
  return (
    <select
      ref={ref}
      className={`w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-ink border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-600 ${className}`.trim()}
      {...props}
    />
  );
});
