import { useState, type FormEvent } from "react";
import { Checkbox, Dialog, Field, Select } from "../../../shared/components";
import {
  useChangeProvider,
  useModels,
  useProviders,
  useRoutes,
  type ApplicationSetup,
  type Provider,
} from "../api";
import { formErrors, kindLabels, providerName } from "../format";
import { FormFooter } from "./FormParts";

type Kind = Provider["kind"];

const NEW = "__new__";
const NEW_MODEL = "__new_model__";

/** The address without the scheme, so that the option stays short. */
const addressOf = (url: string) =>
  url.replace(/^https?:\/\//, "").replace(/\/+$/, "");
const kindOptions = (Object.keys(kindLabels) as Kind[]).map((value) => ({
  value,
  label: kindLabels[value],
}));

/**
 * Everything about the model of an application in one place: the provider
 * (the one in use, one you connected before, or a new one), the model on it
 * and the fallback. A model you name that does not exist yet is added.
 */
export function ChangeModelDialog({
  setup,
  onClose,
  mode = "change",
  taken = [],
}: {
  setup: ApplicationSetup;
  onClose: () => void;
  /** `add` gives the application one more model and leaves its default alone. */
  mode?: "change" | "add";
  /** Models the application has already, left out of the list in `add`. */
  taken?: string[];
}) {
  const adding = mode === "add";
  const {
    application,
    route,
    provider: current,
    primary_model: primary,
    route_shared_with: sharedWith,
  } = setup;
  const providers = useProviders();
  const models = useModels();
  const routes = useRoutes();
  const change = useChangeProvider(setup, adding ? "application" : "route");
  const [choice, setChoice] = useState(current?.id ?? NEW);
  const [kind, setKind] = useState<Kind>("anthropic");
  const [address, setAddress] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [model, setModel] = useState("");
  const available = (models.data ?? []).filter(
    (item) => !adding || !taken.includes(item.id),
  );
  const [modelChoice, setModelChoice] = useState(
    adding ? NEW_MODEL : (primary?.id ?? NEW_MODEL),
  );
  const [fallback, setFallback] = useState(route?.fallback_model_id ?? "");
  const [agreed, setAgreed] = useState(adding || sharedWith.length === 0);
  const [local, setLocal] = useState<Record<string, string>>({});

  const isNew = choice === NEW;
  const isLocal = kind === "ollama";
  const compatible = kind === "openai_compatible";
  const needsAddress = isNew && (isLocal || compatible);
  const needsKey = isNew && !isLocal;
  const server = formErrors(change.error);
  const errors = { ...server.fields, ...local };

  // Which applications use a provider, through the routes of its models.
  const usedBy = (provider: Provider) => {
    const ids = new Set(
      (models.data ?? [])
        .filter((item) => item.provider_id === provider.id)
        .map((item) => item.id),
    );
    const names = new Set(
      (routes.data ?? [])
        .filter(
          (item) =>
            ids.has(item.primary_model_id) ||
            (item.fallback_model_id && ids.has(item.fallback_model_id)),
        )
        .flatMap((item) => item.used_by),
    );
    return [...names];
  };
  // The one in use stays on top. Others that only this application uses are leftovers, so they are hidden.
  const others = (providers.data ?? []).filter((provider) => {
    if (provider.id === current?.id) return false;
    const apps = usedBy(provider);
    return !(
      apps.length > 0 && apps.every((name) => name === application.name)
    );
  });
  const existing = available.filter((item) => item.provider_id === choice);
  const addingModel =
    isNew || modelChoice === NEW_MODEL || existing.length === 0;
  const modelOptions = [
    ...existing.map((item) => ({
      value: item.id,
      label: item.display_name,
      description: item.provider_model,
    })),
    {
      value: NEW_MODEL,
      label: "Add a new model",
      description: "Use a model that is not in the list",
    },
  ];

  const option = (provider: Provider, inUse = false) => {
    const name = providerName(provider);
    const kindName = kindLabels[provider.kind];
    const apps = usedBy(provider);
    return {
      value: provider.id,
      label: name === kindName ? kindName : `${kindName} (${name})`,
      description: [
        provider.base_url ? addressOf(provider.base_url) : "Default address",
        inUse
          ? "in use now"
          : apps.length > 0
            ? `used by ${apps.join(", ")}`
            : "not used yet",
      ].join(" · "),
    };
  };
  const providerOptions = [
    ...(current ? [option(current, true)] : []),
    {
      value: NEW,
      label: "Connect a new provider",
      description: "Enter an address and a key for this application only",
    },
    ...others.map((provider) => option(provider)),
  ];
  // The fallback can be any model, but not the primary one.
  const fallbackOptions = [
    { value: "", label: "None" },
    ...(models.data ?? [])
      .filter((item) => item.id !== (addingModel ? "" : modelChoice))
      .map((item) => ({
        value: item.id,
        label: item.display_name,
        description: item.provider_model,
      })),
  ];

  function pickProvider(value: string) {
    setChoice(value);
    const first =
      !adding && value === current?.id
        ? primary?.id
        : available.find((item) => item.provider_id === value)?.id;
    setModelChoice(first ?? NEW_MODEL);
    setLocal({});
    change.reset();
  }

  function pickKind(next: Kind) {
    setKind(next);
    // A key never moves over to another provider.
    setApiKey("");
    setAddress("");
    setLocal({});
    change.reset();
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    const invalid: Record<string, string> = {};
    if (needsKey && !apiKey.trim()) invalid.api_key = "Enter the API key";
    if (needsAddress && !address.trim()) invalid.base_url = "Enter the address";
    else if (
      needsAddress &&
      (providers.data ?? []).some(
        (item) =>
          item.kind === kind &&
          item.base_url &&
          addressOf(item.base_url).toLowerCase() === addressOf(address.trim()).toLowerCase(),
      )
    )
      invalid.base_url = "A provider with this address exists. Choose it in the list";
    if (addingModel && !model.trim())
      invalid.provider_model = "Enter a model name";
    setLocal(invalid);
    if (Object.keys(invalid).length > 0 || !agreed) return;
    const chosen = addingModel ? undefined : modelChoice;
    const fallbackId = fallback && fallback !== chosen ? fallback : null;
    const unchanged =
      fallbackId === (route?.fallback_model_id ?? null)
        ? undefined
        : fallbackId;
    if (
      !adding &&
      !isNew &&
      chosen === primary?.id &&
      unchanged === undefined
    ) {
      onClose();
      return;
    }
    change.mutate(
      {
        ...(isNew
          ? {
              kind,
              ...(needsAddress && { baseUrl: address.trim() }),
              ...(!isLocal && { apiKey: apiKey.trim() }),
            }
          : { providerId: choice }),
        ...(chosen ? { modelId: chosen } : { model: model.trim() }),
        ...(!adding && unchanged !== undefined && { fallbackId: unchanged }),
      },
      { onSuccess: onClose },
    );
  }

  return (
    <Dialog
      title={adding ? "Add model" : "Change model"}
      subtitle={`${application.name} · applies to new requests right away`}
      width="lg"
      onClose={onClose}
      dismiss={change.isPending ? "none" : "any"}
    >
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <p className="m-0 text-[13px] leading-normal text-muted">
          {adding
            ? "Give this application one more model. Its code can then use the model by name."
            : "Choose the provider and the model for this application. Its code does not change."}
        </p>
        <Select
          label="Provider"
          placeholder="Select a provider"
          value={choice}
          onValueChange={pickProvider}
          options={providerOptions}
          hint={
            isNew || choice === current?.id
              ? undefined
              : "This provider and its key are shared with the applications that use it. Connect a new provider to keep a key for this application only."
          }
        />
        {isNew && (
          <Select
            label="Provider type"
            placeholder="Select a provider type"
            value={kind}
            onValueChange={(value) => pickKind(value as Kind)}
            options={kindOptions}
            error={errors.kind}
          />
        )}
        {needsAddress && (
          <Field
            label="API address"
            placeholder="https://api.example.com/v1"
            type="url"
            autoComplete="off"
            hint={
              isLocal
                ? "For example http://localhost:11434"
                : "For example https://openrouter.ai/api/v1"
            }
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            error={errors.base_url}
          />
        )}
        {needsKey && (
          <Field
            label="API key"
            placeholder="Paste your key"
            type="password"
            autoComplete="off"
            // An API key is not a login. These keep password managers away.
            data-1p-ignore
            data-lpignore="true"
            data-bwignore
            data-form-type="other"
            hint="Stored encrypted. Only this application uses it."
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            error={errors.api_key}
          />
        )}
        {!isNew && existing.length > 0 && (
          <Select
            label="Model"
            placeholder="Select a model"
            value={modelChoice}
            onValueChange={(value) => {
              setModelChoice(value);
              setLocal({});
            }}
            options={modelOptions}
          />
        )}
        {addingModel && (
          <Field
            label={
              isNew || existing.length === 0 ? "Model name" : "New model name"
            }
            placeholder="The name your provider uses"
            hint="Sent to the provider as is"
            value={model}
            onChange={(e) => setModel(e.target.value)}
            error={errors.provider_model}
          />
        )}
        {!adding && (
          <Select
            label="Fallback model"
            placeholder="Select a fallback"
            value={fallback}
            onValueChange={setFallback}
            options={fallbackOptions}
            hint="Used when the main model fails. It can be on another provider."
          />
        )}
        {!adding && sharedWith.length > 0 && (
          <div
            role="status"
            className="flex flex-col gap-2 rounded-[10px] bg-warning-soft px-3.5 py-3 text-[13px] text-warning"
          >
            <span className="font-semibold">This model setup is shared</span>
            <span>
              {sharedWith.join(", ")} also use it, so they switch to the new
              model too.
            </span>
            <label className="flex items-center gap-2">
              <Checkbox
                checked={agreed}
                onCheckedChange={(checked) => setAgreed(checked === true)}
              />
              Switch all of them
            </label>
          </div>
        )}
        <FormFooter
          submitLabel={adding ? "Add model" : "Save changes"}
          pending={change.isPending}
          onCancel={onClose}
          message={server.message}
        />
      </form>
    </Dialog>
  );
}
