# Rollout Runbook: task-061 AI agent access

Source: design §9.4 and §11. Every step below is for the operator: it needs access to the cluster or the database. Nothing here has been run or measured.

Commands assume the `home-hub` namespace and a shell at the repository root.

## Before the merge

### Pre-deployment queries

Run these read-only queries. The first finds memberships whose tenant differs from their household's tenant, which the old `POST /memberships` could have created. **Those users lose access** once membership is enforced. Review every row, and also review `account.memberships` for grants you do not expect.

```sql
SELECT m.id, m.user_id, m.role, m.tenant_id AS membership_tenant, h.tenant_id AS household_tenant
FROM account.memberships m JOIN account.households h ON h.id = m.household_id
WHERE m.tenant_id <> h.tenant_id;
```

The second finds tenants with no household, which are users part-way through onboarding. The new `tenants.created_by_user_id` column is empty for existing rows, so their creator will be refused when creating the first household. Set the column for those tenants after the new `account-service` has started, or delete the unused tenants.

```sql
SELECT t.id, t.name FROM account.tenants t
LEFT JOIN account.households h ON h.tenant_id = t.id
WHERE h.id IS NULL;
```

### Create the internal token Secret

Every service exits at startup without `INTERNAL_SERVICE_TOKEN`. The `internal-service-token` Secret appeared to be missing from the cluster (a client dry run reported it as `created`), so it must exist **before any new image or manifest runs**.

```sh
kubectl -n home-hub get secret internal-service-token
```

If it is not found, create it. The value goes straight from `openssl` to the cluster: it is not printed and does not enter shell history.

```sh
openssl rand -hex 32 | tr -d '\n' | \
  kubectl -n home-hub create secret generic internal-service-token \
    --from-file=INTERNAL_SERVICE_TOKEN=/dev/stdin
```

If it exists, confirm it is not empty without printing it (the output is a byte count of the encoded value, and must not be 0):

```sh
kubectl -n home-hub get secret internal-service-token \
  -o jsonpath='{.data.INTERNAL_SERVICE_TOKEN}' | wc -c
```

### Check the wiring

`tools/routing_test.sh` checks that `/internal` paths are unrouted, that `/mcp` is routed, and that every service gets the token. CI does not run it, so run it by hand:

```sh
tools/routing_test.sh
```

### Record the current images

A merge to `main` publishes each image as both `main` and the commit SHA, and the manifests use `main` with `imagePullPolicy: Always`. Note the SHA now running, for rollback.

## Apply named files only

**Never run `kubectl apply -f deploy/k8s/`.** The directory contains `secrets.example.yaml`, whose placeholders would overwrite the real Secrets. Every command below names its file.

Because of `imagePullPolicy: Always`, any pod that restarts after the merge pulls the new image, even with its old manifest, and the new image exits without the token. Start the rollout soon after the images are published. If something outside this repository deploys automatically on a new image, pause it first.

## The six steps

Services that check membership probe `account-service` at startup and do not listen until it answers. Their old pods keep serving meanwhile. Their startup probe allows five minutes before Kubernetes restarts them.

1. **Queries.** Run the pre-deployment queries above and resolve the results.
2. **Token.** Create the Secret as above. Applying a manifest is what deploys its new version, so the manifests are applied in the order of the next steps, not all at once.
3. **`account-service`.** Deploy it first and confirm the check endpoint answers.

   ```sh
   kubectl apply -f deploy/k8s/account-service.yaml
   kubectl -n home-hub rollout restart deployment/account-service
   kubectl -n home-hub rollout status deployment/account-service
   kubectl -n home-hub logs deployment/account-service --tail=50
   ```

   Confirm the endpoint with the latency check below, which also gives the first measurement.

4. **`auth-service`, then the other services and the frontend.** `auth-service` does not wait for `account-service`; it creates the `auth.api_keys` table on startup.

   ```sh
   kubectl apply -f deploy/k8s/auth-service.yaml
   kubectl -n home-hub rollout restart deployment/auth-service
   kubectl -n home-hub rollout status deployment/auth-service

   for s in calendar category dashboard package productivity recipe shopping sports tracker weather workout; do
     kubectl apply -f "deploy/k8s/$s-service.yaml"
     kubectl -n home-hub rollout restart "deployment/$s-service"
   done
   for s in calendar category dashboard package productivity recipe shopping sports tracker weather workout; do
     kubectl -n home-hub rollout status "deployment/$s-service"
   done

   kubectl apply -f deploy/k8s/frontend.yaml
   kubectl -n home-hub rollout restart deployment/frontend
   kubectl -n home-hub rollout status deployment/frontend
   ```

5. **Smoke test.** In a browser: log in, switch households, run onboarding with a new account, accept an invitation, and open one page of each service. Watch the logs for `request denied` entries from users who should have access.
6. **`mcp-service`, then the route.**

   ```sh
   kubectl apply -f deploy/k8s/mcp-service.yaml
   kubectl -n home-hub rollout status deployment/mcp-service
   ```

   Take both latency measurements now. Then add the `/mcp` route:

   ```sh
   kubectl apply -f deploy/k8s/ingress.yaml
   ```

While the token reaches services at different times, retention reapers may skip a cycle. They treat an unavailable policy as "do nothing".

## Latency measurements

Targets (PRD §8):

- the membership check adds at most **10 ms** at p95 inside the cluster;
- a single-call tool adds at most **100 ms** at p95 on top of its downstream request.

If the membership check misses its target, tune queries or connections. Do not add caching.

### A pod to measure from

It reads the internal token from the Secret, so the value never appears on your machine.

```sh
kubectl -n home-hub apply -f - <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: latency-probe
spec:
  restartPolicy: Never
  containers:
  - name: probe
    image: curlimages/curl
    command: ["sleep", "3600"]
    env:
    - name: INTERNAL_SERVICE_TOKEN
      valueFrom:
        secretKeyRef:
          name: internal-service-token
          key: INTERNAL_SERVICE_TOKEN
EOF
kubectl -n home-hub wait --for=condition=Ready pod/latency-probe
```

Define a helper that reads one time in seconds per line and prints p95 in milliseconds:

```sh
p95() { sort -n | awk '{a[NR]=$1} END {i=int(NR*0.95+0.999); printf "n=%d p95=%.1f ms\n", NR, a[i]*1000}'; }
```

### Membership check (10 ms)

Use your own IDs. The `n` parameter only makes `curl` repeat the request 500 times over one connection, as the services do.

```sh
USER_ID=... TENANT_ID=... HOUSEHOLD_ID=...
URL="http://account-service:8080/internal/memberships/check?user_id=$USER_ID&tenant_id=$TENANT_ID&household_id=$HOUSEHOLD_ID"

# Once, to confirm the answer is 200 with "allowed":true
kubectl -n home-hub exec latency-probe -- sh -c \
  'curl -s -w "\n%{http_code}\n" -H "Authorization: Bearer $INTERNAL_SERVICE_TOKEN" "$1"' sh "$URL"

# 500 times
kubectl -n home-hub exec latency-probe -- sh -c \
  'curl -s -o /dev/null -w "%{time_total}\n" -H "Authorization: Bearer $INTERNAL_SERVICE_TOKEN" "$1&n=[1-500]"' sh "$URL" | p95
```

### Tool overhead (100 ms)

Create a **read only** key in Settings. Read it without echoing, and pass it to the pod on standard input. The tool is `list_categories`, which makes one downstream request, `GET /api/v1/categories`. Keep to 100 calls: a key is limited to 120 a minute.

```sh
read -rs KEY

# The tool, through mcp-service. Check one response first: it must not contain "isError":true.
printf '%s\n' "$KEY" | kubectl -n home-hub exec -i latency-probe -- sh -c '
  read -r KEY
  BODY="{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"list_categories\",\"arguments\":{}}}"
  call() { curl -s -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" -H "Accept: application/json, text/event-stream" -d "$BODY" "$@"; }
  call http://mcp-service:8080/mcp >&2; echo >&2
  call -o /dev/null -w "%{time_total}\n" "http://mcp-service:8080/mcp?n=[1-100]"
' | p95

# The same downstream request, direct. The agent token lives 60 seconds.
printf '%s\n' "$KEY" | kubectl -n home-hub exec -i latency-probe -- sh -c '
  read -r KEY
  JWT=$(printf "{\"key\":\"%s\"}" "$KEY" | curl -s -H "Authorization: Bearer $INTERNAL_SERVICE_TOKEN" -d @- \
        http://auth-service:8080/internal/api-keys/exchange | sed -n "s/.*\"token\":\"\([^\"]*\)\".*/\1/p")
  curl -s -o /dev/null -w "%{time_total}\n" -b "access_token=$JWT" "http://category-service:8080/api/v1/categories?n=[1-100]"
' | p95

unset KEY
```

The overhead is the first p95 minus the second. It includes the key exchange, which includes a membership check. A difference of two p95 values is an estimate; repeat a few times, a minute apart, before judging a result near the limit.

Afterwards, revoke the key and remove the pod:

```sh
kubectl -n home-hub delete pod latency-probe
```

## Agent scenarios (manual)

After the route is live, create a key in Settings and connect Claude Code with the command the dialog shows. Confirm each:

- [ ] Claude Code connects and lists the tools.
- [ ] The agent finds uncategorized ingredients and categorizes them in bulk.
- [ ] The agent creates a recipe, resolves its ingredients and renormalizes it.
- [ ] The agent merges two ingredients, and the source no longer exists.
- [ ] The agent creates a shopping list, adds several items in one call and imports a meal plan.
- [ ] A read-only key shows no write tools, and calling one changes nothing.
- [ ] The API key sent to a public REST endpoint gets 401.
- [ ] The 121st tool call within a minute is rejected with a retry time.
- [ ] Each write produces one log entry in `mcp-service`, with IDs only and no content.
- [ ] A revoked key gets 401 on the next request, in an open session too.
- [ ] After a member is removed, their next browser request and next agent request are both refused.

Also confirm that `https://<host>/internal/memberships/check` returns the frontend page, not a service answer.

## Rollback

In this order:

1. Remove the `/mcp` path from both hosts in `deploy/k8s/ingress.yaml` and apply that file. This alone disables agents.
2. Roll back the other services (and the frontend) **before** `account-service`, because new pods of those services need its check endpoint.
3. Roll back `account-service` last.

The manifests use the `main` tag, so roll back by naming the previous commit's image, for example:

```sh
kubectl -n home-hub set image deployment/recipe-service \
  recipe-service=registry.tumidanski/jtumidanski/home-hub-recipe-service:<previous-sha>
```

Re-applying a manifest returns the service to `main`, so revert the merge on `main` as well. The schema changes only add a table and a nullable column, which the old code ignores. The Secret can stay.
