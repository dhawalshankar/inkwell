import { CircleUser, Menu } from "lucide-react";
import { useState, type ReactNode } from "react";
import { NavLink, useLocation } from "react-router";
import { useMe } from "../api/auth";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { Button, Sheet, SheetContent, SheetTrigger } from "../ui";
import { navItems, pageSlugs } from "./nav";
import { ThemeMenu } from "./ThemeMenu";

const container = "mx-auto w-full max-w-5xl px-4";

function Brand() {
  return (
    <NavLink to="/" className="flex items-center gap-2 text-text no-underline">
      <svg viewBox="0 0 24 24" aria-hidden className="size-6">
        <path d="M12 2C9 8 4.5 11.5 4.5 15.5a7.5 7.5 0 0 0 15 0C19.5 11.5 15 8 12 2Z" fill="var(--accent)" />
        <path d="M9 15.5a3 3 0 0 0 3 3" fill="none" stroke="var(--accent-fg)" strokeWidth="1.6" strokeLinecap="round" />
      </svg>
      <span className="font-display text-xl font-semibold [font-variation-settings:'SOFT'_100]">{de.site.name}</span>
    </NavLink>
  );
}

function NavLinks({ vertical }: { vertical?: boolean }) {
  return navItems.map((item) => (
    <NavLink
      key={item.to}
      to={item.to}
      className={({ isActive }) =>
        cn(
          "rounded-lg font-medium no-underline transition-colors duration-150",
          vertical ? "block px-3 py-3 text-lg" : "px-3 py-2 text-sm",
          isActive ? "bg-surface-2 text-text" : "text-muted hover:text-text",
        )
      }
    >
      {item.label}
    </NavLink>
  ));
}

// AccountLink shows in the header once someone is logged in; visitors find
// "Anmelden" in the footer, since the public site needs no account.
function AccountLink() {
  const { account } = useMe();
  if (!account) return null;
  return (
    <Button asChild variant="ghost" size="icon" aria-label={`${de.auth.account}: ${account.name}`}>
      <NavLink to="/konto">
        <CircleUser />
      </NavLink>
    </Button>
  );
}

function FooterLogin() {
  const { account, isPending } = useMe();
  if (account || isPending) return null;
  return (
    <li>
      <NavLink to="/login" className="text-muted hover:text-text">
        {de.auth.login}
      </NavLink>
    </li>
  );
}

function MobileNav() {
  // Open state is tied to the path it was opened on, so any navigation (link,
  // back gesture, history) closes the sheet.
  const { pathname } = useLocation();
  const [openOn, setOpenOn] = useState<string | null>(null);
  const open = openOn === pathname;
  const setOpen = (next: boolean) => setOpenOn(next ? pathname : null);
  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={de.nav.openMenu} className="lg:hidden">
          <Menu />
        </Button>
      </SheetTrigger>
      <SheetContent title={de.nav.menu}>
        <nav aria-label={de.nav.label} className="flex flex-col gap-1">
          <NavLinks vertical />
        </nav>
      </SheetContent>
    </Sheet>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col">
      <a
        href="#main"
        className="sr-only z-50 rounded-md bg-surface px-3 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
      >
        {de.site.skipToContent}
      </a>
      <header className="sticky top-0 z-30 border-b border-border bg-bg/85 backdrop-blur-md">
        <div className={cn(container, "flex h-14 items-center gap-4")}>
          <Brand />
          <nav aria-label={de.nav.label} className="hidden items-center gap-1 lg:flex">
            <NavLinks />
          </nav>
          <div className="ml-auto flex items-center gap-1">
            <AccountLink />
            <ThemeMenu />
            <MobileNav />
          </div>
        </div>
      </header>
      <main id="main" className={cn(container, "flex-1 py-8")}>
        {children}
      </main>
      <footer className="border-t border-border">
        <div className={cn(container, "flex flex-col gap-4 py-8 text-sm text-muted")}>
          <p className="font-medium text-text">{de.site.title}</p>
          <nav aria-label={de.footer.pagesLabel}>
            <ul className="flex flex-wrap gap-x-4 gap-y-2">
              {pageSlugs.map((slug) => (
                <li key={slug}>
                  <NavLink to={`/${slug}`} className="text-muted hover:text-text">
                    {de.pages.titles[slug]}
                  </NavLink>
                </li>
              ))}
              <FooterLogin />
            </ul>
          </nav>
          <p className="max-w-2xl">{de.footer.disclaimer}</p>
        </div>
      </footer>
    </div>
  );
}
