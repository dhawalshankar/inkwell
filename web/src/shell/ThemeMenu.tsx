import { Monitor, Moon, Sun } from "lucide-react";
import { de } from "../i18n/de";
import { useThemePreference, type ThemePreference } from "../lib/theme";
import {
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "../ui";

const options = [
  { value: "dark", label: de.theme.dark, Icon: Moon },
  { value: "light", label: de.theme.light, Icon: Sun },
  { value: "system", label: de.theme.system, Icon: Monitor },
] as const;

export function ThemeMenu() {
  const [pref, setPref] = useThemePreference();
  const Current = options.find((o) => o.value === pref)!.Icon;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={de.theme.label}>
          <Current />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        <DropdownMenuLabel>{de.theme.label}</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={pref} onValueChange={(v) => setPref(v as ThemePreference)}>
          {options.map(({ value, label, Icon }) => (
            <DropdownMenuRadioItem key={value} value={value}>
              <Icon /> {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
