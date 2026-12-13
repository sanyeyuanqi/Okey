import { channelTypeOf } from '@/constants/nasubChannelTypes'

// Keep quote labels specific to the model family; other pages name the upload adapter.
const familyNames: Record<string, string> = {
  google_as_gemini: 'Google AI Studio',
  aws_bedrock: 'AWS Bedrock',
  azure_gpt: 'Azure OpenAI',
  google_vt_gemini: 'Vertex AI Gemini',
  openrouter_claude: 'OpenRouter Claude'
}

export const quoteFamilyOrder = [
  'anthropic_claude', 'openai_gpt', 'google_as_gemini', 'aws_bedrock',
  'azure_gpt', 'azure_claude', 'google_vt_gemini', 'openrouter_claude'
]

export function quoteFamily(type: number, t: (key: string) => string) {
  const channel = channelTypeOf(type)
  const code = channel.code ?? ''
  const name = code === 'anthropic_claude' ? t('modelQuotes.editor.anthropicOfficial') : familyNames[code] ?? channel.name
  return { name, code, label: code ? `${name} (${code})` : name }
}
