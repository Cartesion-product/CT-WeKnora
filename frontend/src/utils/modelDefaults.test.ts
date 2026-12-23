import assert from 'node:assert/strict'
import test from 'node:test'
import { isDefaultModelForType, resolveSavedChatModelId, selectInitialModelId } from './modelDefaults'

test('creation picks independent vision, chat and ASR defaults', () => {
  const models = [
    { id: 'chat', type: 'KnowledgeQA', is_default: true, parameters: { supports_vision: true } },
    { id: 'vision', type: 'KnowledgeQA', default_for: ['VLLM'], parameters: { supports_vision: true } },
    { id: 'asr-first', type: 'ASR' },
    { id: 'asr-default', type: 'ASR', is_default: true },
  ]
  assert.equal(selectInitialModelId(models, 'KnowledgeQA'), 'chat')
  assert.equal(selectInitialModelId(models, 'VLLM'), 'vision')
  assert.equal(selectInitialModelId(models, 'ASR'), 'asr-default')
  assert.equal(isDefaultModelForType(models[0], 'VLLM'), false)
  assert.equal(isDefaultModelForType(models[1], 'VLLM'), true)
  assert.equal(isDefaultModelForType(models[1], 'KnowledgeQA'), false)
})

test('vision fallback prefers a native default and skips unavailable models', () => {
  const models = [
    { id: 'chat', type: 'KnowledgeQA', is_default: true, parameters: { supports_vision: true } },
    { id: 'inactive', type: 'VLLM', default_for: ['VLLM'], status: 'downloading' },
    { id: 'native', type: 'VLLM', is_default: true },
  ]
  assert.equal(selectInitialModelId(models, 'VLLM'), 'native')
  assert.equal(selectInitialModelId(models.slice(0, 2), 'VLLM'), 'chat')
  assert.equal(selectInitialModelId(models, 'ASR'), null)
})

test('a saved provider model name resolves to the unique chat ID even when vision shares the name', () => {
  const name = 'deepseek-v4.1-flash-1017'
  const models = [
    { id: 'ct-weknora-vision', type: 'VLLM', name },
    { id: 'ct-weknora-chat', type: 'KnowledgeQA', name },
  ]
  assert.equal(resolveSavedChatModelId(name, models), 'ct-weknora-chat')
  assert.equal(resolveSavedChatModelId('ct-weknora-chat', models), 'ct-weknora-chat')
  assert.equal(resolveSavedChatModelId('ct-weknora-vision', models), null)
})

test('a stale or ambiguous saved reference requires an explicit chat model selection', () => {
  const models = [
    { id: 'first', type: 'KnowledgeQA', name: 'same', is_default: true },
    { id: 'second', type: 'KnowledgeQA', name: 'same' },
  ]
  assert.equal(resolveSavedChatModelId('same', models), null)
  assert.equal(resolveSavedChatModelId('unknown', models), null)
  assert.equal(resolveSavedChatModelId('same', []), null)
  assert.equal(resolveSavedChatModelId('second', models), 'second')
})
