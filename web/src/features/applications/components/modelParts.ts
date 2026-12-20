import type { Model } from '../api'

export const modelLabel = (model: Model | null) => (model ? `${model.display_name} (${model.provider_model})` : 'None')
