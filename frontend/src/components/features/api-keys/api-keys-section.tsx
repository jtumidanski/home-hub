import { useState } from "react";
import { KeyRound } from "lucide-react";
import { useApiKeys, useRevokeApiKey } from "@/lib/hooks/api/use-api-keys";
import { useHouseholds } from "@/lib/hooks/api/use-households";
import {
  apiKeyAccessLevelLabelMap,
  apiKeyStatusLabelMap,
  type ApiKey,
  type ApiKeyStatus,
} from "@/types/models/api-key";
import { ConfirmDialog } from "@/components/common/confirm-dialog";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorCard } from "@/components/common/error-card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { CreateApiKeyDialog } from "./create-api-key-dialog";

const STATUS_VARIANTS: Record<ApiKeyStatus, "success" | "warning" | "secondary"> = {
  active: "success",
  expired: "warning",
  revoked: "secondary",
};

const formatDate = (iso: string) => new Date(iso).toLocaleDateString();

function ApiKeyRow({
  apiKey,
  householdName,
  onRevoke,
}: {
  apiKey: ApiKey;
  householdName: string;
  onRevoke: () => void;
}) {
  const { name, key_prefix, access_level, status, created_at, expires_at, last_used_at } = apiKey.attributes;
  const nameId = `api-key-${apiKey.id}`;

  return (
    <li
      aria-labelledby={nameId}
      className="flex flex-col gap-3 rounded-lg border p-3 sm:flex-row sm:items-start sm:justify-between"
    >
      <div className="min-w-0 space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <span id={nameId} className="font-medium break-all">
            {name}
          </span>
          <Badge variant={STATUS_VARIANTS[status]}>{apiKeyStatusLabelMap[status]}</Badge>
        </div>
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          <dt className="text-muted-foreground">Prefix</dt>
          <dd className="font-mono break-all">{key_prefix}</dd>
          <dt className="text-muted-foreground">Household</dt>
          <dd>{householdName}</dd>
          <dt className="text-muted-foreground">Access</dt>
          <dd>{apiKeyAccessLevelLabelMap[access_level]}</dd>
          <dt className="text-muted-foreground">Created</dt>
          <dd>{formatDate(created_at)}</dd>
          <dt className="text-muted-foreground">Expires</dt>
          <dd>{expires_at ? formatDate(expires_at) : "Never"}</dd>
          <dt className="text-muted-foreground">Last used</dt>
          <dd>{last_used_at ? formatDate(last_used_at) : "Never used"}</dd>
        </dl>
      </div>
      {status === "active" && (
        <Button variant="outline" size="sm" aria-label={`Revoke ${name}`} onClick={onRevoke}>
          Revoke
        </Button>
      )}
    </li>
  );
}

export function ApiKeysSection() {
  const apiKeys = useApiKeys();
  const households = useHouseholds();
  const revokeApiKey = useRevokeApiKey();
  const [isCreateOpen, setCreateOpen] = useState(false);
  const [keyToRevoke, setKeyToRevoke] = useState<ApiKey | null>(null);

  const householdName = (id: string) => {
    if (households.isPending) return "Loading…";
    if (households.isError) return "Unavailable";
    return households.data?.data.find((h) => h.id === id)?.attributes.name ?? "Another household";
  };

  const renderKeys = () => {
    if (apiKeys.isPending) {
      return (
        <div role="status" aria-label="Loading API keys" className="space-y-2">
          <Skeleton className="h-24 w-full" />
          <Skeleton className="h-24 w-full" />
        </div>
      );
    }
    // A failed background refetch keeps the list already on screen.
    if (apiKeys.isError && !apiKeys.data) {
      return (
        <div className="space-y-2">
          <ErrorCard message="Failed to load API keys" />
          <Button variant="outline" size="sm" onClick={() => apiKeys.refetch()}>
            Retry
          </Button>
        </div>
      );
    }
    const keys = apiKeys.data?.data ?? [];
    if (keys.length === 0) {
      return (
        <EmptyState
          icon={KeyRound}
          title="No API keys"
          description="Create a key to connect an AI agent to one household."
          headingLevel="h3"
          className="py-6"
        />
      );
    }
    return (
      <ul className="space-y-3">
        {keys.map((apiKey) => (
          <ApiKeyRow
            key={apiKey.id}
            apiKey={apiKey}
            householdName={householdName(apiKey.attributes.household_id)}
            onRevoke={() => setKeyToRevoke(apiKey)}
          />
        ))}
      </ul>
    );
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>API keys</CardTitle>
        <CardDescription>Let an AI agent work with one of your households.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <Button variant="outline" onClick={() => setCreateOpen(true)}>
          Create API key
        </Button>
        {renderKeys()}
      </CardContent>

      {/* Mounted only while open, so each opening starts clean and closing drops all its state. */}
      {isCreateOpen && <CreateApiKeyDialog open onOpenChange={setCreateOpen} />}

      <ConfirmDialog
        open={keyToRevoke !== null}
        onOpenChange={() => setKeyToRevoke(null)}
        title="Revoke API key?"
        description={`"${keyToRevoke?.attributes.name ?? ""}" will stop working immediately. This cannot be undone.`}
        confirmLabel="Revoke key"
        pending={revokeApiKey.isPending}
        pendingLabel="Revoking…"
        onConfirm={() => {
          if (keyToRevoke) revokeApiKey.mutate(keyToRevoke.id, { onSettled: () => setKeyToRevoke(null) });
        }}
      />
    </Card>
  );
}
