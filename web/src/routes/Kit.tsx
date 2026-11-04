import { useState } from "react";
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  CardTitle,
  Dialog,
  DialogClose,
  DialogContent,
  DialogTrigger,
  EmptyState,
  ErrorState,
  Select,
  Sheet,
  SheetContent,
  SheetTrigger,
  Skeleton,
  Table,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  TD,
  TH,
  Tooltip,
  TR,
  useToast,
} from "../ui";

const inks = ["amber", "amethyst", "emerald", "ruby", "sapphire", "steel"];

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
      </CardHeader>
      <CardBody className="flex flex-wrap items-center gap-3">{children}</CardBody>
    </Card>
  );
}

export default function Kit() {
  const toast = useToast();
  const [division, setDivision] = useState("1");
  return (
    <div className="space-y-6">
      <h1 className="text-3xl">UI-Kit</h1>
      <Section title="Buttons">
        <Button>Primär</Button>
        <Button variant="secondary">Sekundär</Button>
        <Button variant="ghost">Ghost</Button>
        <Button variant="danger">Löschen</Button>
        <Button size="sm">Klein</Button>
        <Button disabled>Deaktiviert</Button>
      </Section>
      <Section title="Badges">
        <Badge>neutral</Badge>
        <Badge tone="accent">accent</Badge>
        <Badge tone="success">beendet</Badge>
        <Badge tone="warning">OT</Badge>
        <Badge tone="danger">live</Badge>
        <Badge tone="amethyst">amethyst</Badge>
        <Badge tone="steel">steel</Badge>
      </Section>
      <Section title="Tinten">
        {inks.map((ink) => (
          <div
            key={ink}
            className="rounded-lg px-3 py-2 text-sm font-medium"
            style={{ background: `var(--ink-${ink}-soft)`, color: `var(--ink-${ink})` }}
          >
            {ink}
          </div>
        ))}
      </Section>
      <Section title="Overlays">
        <Dialog>
          <DialogTrigger asChild>
            <Button variant="secondary">Dialog</Button>
          </DialogTrigger>
          <DialogContent title="Ergebnis löschen?" description="Das lässt sich nicht rückgängig machen.">
            <div className="flex justify-end gap-2">
              <DialogClose asChild>
                <Button variant="secondary">Abbrechen</Button>
              </DialogClose>
              <DialogClose asChild>
                <Button variant="danger">Löschen</Button>
              </DialogClose>
            </div>
          </DialogContent>
        </Dialog>
        <Sheet>
          <SheetTrigger asChild>
            <Button variant="secondary">Sheet</Button>
          </SheetTrigger>
          <SheetContent title="Bottom Sheet">
            <p className="text-muted">Inhalt</p>
          </SheetContent>
        </Sheet>
        <Tooltip content="Ein Tooltip">
          <Button variant="secondary">Tooltip</Button>
        </Tooltip>
        <Button variant="secondary" onClick={() => toast({ title: "Gespeichert", tone: "success" })}>
          Toast
        </Button>
        <Select
          label="Division"
          value={division}
          onValueChange={setDivision}
          options={[
            { value: "1", label: "Division 1" },
            { value: "2", label: "Division 2" },
          ]}
        />
      </Section>
      <Card>
        <CardBody>
          <Tabs defaultValue="a">
            <TabsList>
              <TabsTrigger value="a">Tabelle</TabsTrigger>
              <TabsTrigger value="b">Spieltage</TabsTrigger>
            </TabsList>
            <TabsContent value="a">
              <Table>
                <thead>
                  <tr>
                    <TH align="left">Team</TH>
                    <TH>Pkt</TH>
                  </tr>
                </thead>
                <tbody>
                  <TR>
                    <TD align="left">Ink Crows</TD>
                    <TD>9</TD>
                  </TR>
                  <TR>
                    <TD align="left">Battle Bears</TD>
                    <TD>6</TD>
                  </TR>
                </tbody>
              </Table>
            </TabsContent>
            <TabsContent value="b">
              <Skeleton className="h-24 w-full" />
            </TabsContent>
          </Tabs>
        </CardBody>
      </Card>
      <Card>
        <EmptyState title="Noch keine Spiele">Sobald der erste Spieltag steht, erscheint er hier.</EmptyState>
        <ErrorState message="HTTP 502" onRetry={() => {}} />
      </Card>
    </div>
  );
}
