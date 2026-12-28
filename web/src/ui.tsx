import { forwardRef } from "react";
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from "react";
import { Button as BaseButton } from "@base-ui/react/button";
import { Checkbox } from "@base-ui/react/checkbox";
import { Input } from "@base-ui/react/input";
import { Select } from "@base-ui/react/select";
import { Toggle } from "@base-ui/react/toggle";
import { ToggleGroup } from "@base-ui/react/toggle-group";
import { Check, ChevronDown } from "lucide-react";

function classes(...values: Array<string | false | undefined>) {
  return values.filter(Boolean).join(" ");
}

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "default" | "primary";
  size?: "default" | "small";
};

export function Button({ variant = "default", size = "default", className, ...props }: ButtonProps) {
  return (
    <BaseButton
      className={classes("button", variant === "primary" && "button-primary", size === "small" && "button-small", className)}
      {...props}
    />
  );
}

export function IconButton({ className, ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return <BaseButton className={classes("icon-button", className)} {...props} />;
}

export const TextInput = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(function TextInput(
  { className, ...props },
  ref,
) {
  return (
    <Input
      className={className}
      {...props}
      ref={(node) => {
        const input = node instanceof HTMLInputElement ? node : null;
        if (typeof ref === "function") ref(input);
        else if (ref) ref.current = input;
      }}
    />
  );
});

export function SelectField({
  id, label, value, onChange, options, className,
}: {
  id?: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: { value: string; label: string }[];
  className?: string;
}) {
  const items = Object.fromEntries(options.map((option) => [option.value, option.label]));
  return (
    <Select.Root items={items} value={value} onValueChange={(next) => { if (next) onChange(next); }}>
      <Select.Trigger id={id} className={classes("select-trigger", className)} aria-label={label}>
        <Select.Value />
        <Select.Icon className="select-icon"><ChevronDown size={16} aria-hidden="true" /></Select.Icon>
      </Select.Trigger>
      <Select.Portal>
        <Select.Positioner className="select-positioner" sideOffset={6} align="start" alignItemWithTrigger={false}>
          <Select.Popup className="select-popup">
            <Select.List>
              {options.map((option) => (
                <Select.Item key={option.value} value={option.value} className="select-item">
                  <Select.ItemText>{option.label}</Select.ItemText>
                  <Select.ItemIndicator className="select-indicator">
                    <Check size={14} aria-hidden="true" />
                  </Select.ItemIndicator>
                </Select.Item>
              ))}
            </Select.List>
          </Select.Popup>
        </Select.Positioner>
      </Select.Portal>
    </Select.Root>
  );
}

export function ExclusiveToggleGroup<T extends string>({
  label, value, onChange, options, className, itemClassName,
}: {
  label: string;
  value: T;
  onChange: (value: T) => void;
  options: { value: T; label: ReactNode; ariaLabel?: string; title?: string }[];
  className?: string;
  itemClassName?: string;
}) {
  return (
    <ToggleGroup
      className={className}
      aria-label={label}
      value={[value]}
      onValueChange={(next) => {
        const chosen = next[0];
        if (chosen) onChange(chosen as T);
      }}
    >
      {options.map((option) => (
        <Toggle key={option.value} value={option.value} className={itemClassName} aria-label={option.ariaLabel} title={option.title}>
          {option.label}
        </Toggle>
      ))}
    </ToggleGroup>
  );
}

export function CheckBox({
  checked, onCheckedChange, label, children, className,
}: {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  label: string;
  children?: ReactNode;
  className?: string;
}) {
  const control = (
    <Checkbox.Root
      className="checkbox"
      checked={checked}
      onCheckedChange={onCheckedChange}
      aria-label={children ? undefined : label}
    >
      <Checkbox.Indicator className="checkbox-indicator">
        <Check size={12} aria-hidden="true" />
      </Checkbox.Indicator>
    </Checkbox.Root>
  );
  if (!children) return control;
  return (
    <label className={classes("check-option", className)}>
      {control}
      {children}
    </label>
  );
}
