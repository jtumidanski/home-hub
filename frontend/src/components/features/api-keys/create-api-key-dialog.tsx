import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Copy, Loader2 } from "lucide-react";
import { useTenant } from "@/context/tenant-context";
import { useCreateApiKey } from "@/lib/hooks/api/use-api-keys";
import { useHouseholds } from "@/lib/hooks/api/use-households";
import {
  createApiKeyDefaults,
  createApiKeySchema,
  type CreateApiKeyFormData,
} from "@/lib/schemas/api-key.schema";
import { isConflictError, isValidationError } from "@/lib/api/errors";
import { apiKeyAccessLevelLabelMap, buildSetupCommand } from "@/types/models/api-key";
import { ErrorCard } from "@/components/common/error-card";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { StatusBanner } from "@/components/ui/status-banner";

const EXPIRY_OPTIONS: { value: CreateApiKeyFormData["expiresInDays"]; label: string }[] = [
  { value: 30, label: "30 days" },
  { value: 90, label: "90 days" },
  { value: 365, label: "1 year" },
  { value: null, label: "Never" },
];

// The select cannot use null as an item value: base-ui reads it as "no selection".
const expiryValue = (days: CreateApiKeyFormData["expiresInDays"]) => String(days ?? "never");

function CopyableValue({ label, copyLabel, value }: { label: string; copyLabel: string; value: string }) {
  const [status, setStatus] = useState<"idle" | "copied" | "failed">("idle");

  const copy = async () => {
    try {
      // navigator.clipboard is missing outside secure contexts (plain HTTP on a LAN).
      await navigator.clipboard.writeText(value);
      setStatus("copied");
    } catch {
      setStatus("failed");
    }
  };

  return (
    <div className="min-w-0 space-y-2">
      <p className="text-sm font-medium">{label}</p>
      <code className="block rounded-md bg-muted p-2 text-xs break-all whitespace-pre-wrap select-all">
        {value}
      </code>
      <Button type="button" variant="outline" size="sm" onClick={copy}>
        <Copy aria-hidden="true" className="mr-2 h-4 w-4" />
        {copyLabel}
      </Button>
      <p role="status" className="text-sm text-muted-foreground">
        {status === "copied" && "Copied to clipboard"}
        {status === "failed" && "Copying failed. Select the text and copy it manually."}
      </p>
    </div>
  );
}

interface CreateApiKeyDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function CreateApiKeyDialog({ open, onOpenChange }: CreateApiKeyDialogProps) {
  const { household } = useTenant();
  const householdsQuery = useHouseholds();
  const households = householdsQuery.data?.data ?? [];
  const createApiKey = useCreateApiKey();
  // The only place the full key is kept, apart from the mutation reset on close.
  const [createdKey, setCreatedKey] = useState<string | null>(null);
  const [submitError, setSubmitError] = useState<string | null>(null);

  const form = useForm<CreateApiKeyFormData>({
    resolver: zodResolver(createApiKeySchema),
    defaultValues: createApiKeyDefaults(household?.id ?? ""),
  });
  const accessLevel = useWatch({ control: form.control, name: "accessLevel" });

  const close = () => {
    setCreatedKey(null);
    setSubmitError(null);
    createApiKey.reset();
    form.reset(createApiKeyDefaults(household?.id ?? ""));
    onOpenChange(false);
  };

  // Escape, outside press and the close button all arrive here. They are ignored
  // while the key is on its way or on screen, because it cannot be shown again.
  const handleOpenChange = (next: boolean) => {
    if (next || createApiKey.isPending || createdKey !== null) return;
    close();
  };

  const onSubmit = async (values: CreateApiKeyFormData) => {
    setSubmitError(null);
    if (!households.some((h) => h.id === values.householdId)) {
      form.setError("householdId", { message: "Choose a household" });
      return;
    }
    try {
      const response = await createApiKey.mutateAsync(values);
      setCreatedKey(response.data.attributes.key);
    } catch (error) {
      setSubmitError(
        isConflictError(error) || isValidationError(error) ? error.message : "Failed to create API key",
      );
    }
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        className="sm:max-w-md"
        showCloseButton={createdKey === null && !createApiKey.isPending}
      >
        <DialogHeader>
          <DialogTitle>{createdKey === null ? "Create API key" : "API key created"}</DialogTitle>
        </DialogHeader>

        {createdKey !== null ? (
          <div className="min-w-0 space-y-4">
            <StatusBanner variant="warning">You won&apos;t be able to see this key again.</StatusBanner>
            <CopyableValue label="API key" copyLabel="Copy API key" value={createdKey} />
            <CopyableValue
              label="Claude Code setup command"
              copyLabel="Copy setup command"
              value={buildSetupCommand(window.location.origin, createdKey)}
            />
            <Button type="button" className="w-full" onClick={close}>
              Done
            </Button>
          </div>
        ) : (
          <Form {...form}>
            <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4">
              <FormField
                control={form.control}
                name="name"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Name</FormLabel>
                    <FormControl>
                      <Input placeholder="For example, Claude Code on my laptop" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="householdId"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Household</FormLabel>
                    <Select value={field.value} onValueChange={(value) => field.onChange(value ?? "")}>
                      <FormControl>
                        <SelectTrigger className="w-full">
                          <SelectValue>
                            {(value: string) =>
                              households.find((h) => h.id === value)?.attributes.name ?? "Select a household"
                            }
                          </SelectValue>
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        {households.map((h) => (
                          <SelectItem key={h.id} value={h.id}>
                            {h.attributes.name}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
              {householdsQuery.isError && (
                <div className="space-y-2">
                  <ErrorCard message="Failed to load households" />
                  <Button type="button" variant="outline" size="sm" onClick={() => householdsQuery.refetch()}>
                    Retry
                  </Button>
                </div>
              )}
              <FormField
                control={form.control}
                name="accessLevel"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Access level</FormLabel>
                    <FormControl>
                      <RadioGroup
                        aria-label="Access level"
                        className="flex-wrap"
                        value={field.value}
                        onValueChange={field.onChange}
                      >
                        <RadioGroupItem value="read">{apiKeyAccessLevelLabelMap.read}</RadioGroupItem>
                        <RadioGroupItem value="read_write">{apiKeyAccessLevelLabelMap.read_write}</RadioGroupItem>
                      </RadioGroup>
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              {accessLevel === "read_write" && (
                <StatusBanner variant="warning">
                  The agent will be able to permanently delete and merge data.
                </StatusBanner>
              )}
              <FormField
                control={form.control}
                name="expiresInDays"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Expires</FormLabel>
                    <Select
                      value={expiryValue(field.value)}
                      onValueChange={(value) => {
                        const option = EXPIRY_OPTIONS.find((o) => expiryValue(o.value) === value);
                        if (option) field.onChange(option.value);
                      }}
                    >
                      <FormControl>
                        <SelectTrigger className="w-full">
                          <SelectValue>
                            {(value: string) => EXPIRY_OPTIONS.find((o) => expiryValue(o.value) === value)?.label}
                          </SelectValue>
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        {EXPIRY_OPTIONS.map((option) => (
                          <SelectItem key={expiryValue(option.value)} value={expiryValue(option.value)}>
                            {option.label}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
              {submitError && <ErrorCard message={submitError} />}
              <Button
                type="submit"
                className="w-full"
                disabled={createApiKey.isPending || householdsQuery.isPending}
              >
                {createApiKey.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                Create key
              </Button>
            </form>
          </Form>
        )}
      </DialogContent>
    </Dialog>
  );
}
