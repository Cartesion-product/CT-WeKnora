export interface ModelDefaultCandidate {
  id?: string
  name?: string
  type: string
  status?: string
  is_default?: boolean
  default_for?: string[]
  parameters?: { supports_vision?: boolean }
}

export function modelSupportsType(model: ModelDefaultCandidate, modelType: string): boolean {
  return model.type === modelType
    || (modelType === 'VLLM' && model.type === 'KnowledgeQA' && model.parameters?.supports_vision === true)
}

export function isDefaultModelForType(model: ModelDefaultCandidate, modelType: string): boolean {
  return Boolean(model.default_for?.includes(modelType) || (model.type === modelType && model.is_default))
}

/** Resolve legacy knowledge bases that stored the provider model name as the ID. */
export function resolveSavedChatModelId(
  value: string,
  models: readonly ModelDefaultCandidate[],
): string | null {
  if (!value) return null
  const byId = models.find(model => model.id === value)
  if (byId) return byId.type === 'KnowledgeQA' ? value : null

  const matches = models.filter(model =>
    model.type === 'KnowledgeQA' && model.id && model.name === value,
  )
  return matches.length === 1 ? matches[0]?.id ?? null : null
}

/**
 * Pick a creation-time model: prefer the declared default, fall back to the
 * first active model.
 */
export function selectInitialModelId(
  models: readonly ModelDefaultCandidate[],
  modelType: string,
): string | null {
  const active = models.filter(
    model => Boolean(model.id?.trim())
      && modelSupportsType(model, modelType)
      && (!model.status || model.status === 'active'),
  )
  const chosen = active.find(model => model.default_for?.includes(modelType))
    ?? active.find(model => isDefaultModelForType(model, modelType))
    ?? active[0]
  return chosen?.id?.trim() ?? null
}
