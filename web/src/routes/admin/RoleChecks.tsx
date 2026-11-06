import type { Role } from "../../api/auth";
import { de } from "../../i18n/de";

// RoleChecks is a group of checkboxes, one per role.
export function RoleChecks({ roles, value, onChange }: { roles: Role[]; value: Role[]; onChange: (next: Role[]) => void }) {
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1 text-sm font-medium">{de.admin.accounts.rolesLabel}</legend>
      <div className="flex flex-wrap gap-x-5 gap-y-2">
        {roles.map((r) => (
          <label key={r} className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={value.includes(r)}
              onChange={(e) => onChange(e.target.checked ? [...value, r] : value.filter((v) => v !== r))}
            />
            {de.auth.roleNames[r]}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
