import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { all, choose, closePage, one, read, show, texts } from '../../../features/page';
import { prefs } from '../../lib/prefs.svelte';
import { newDraft } from '../profile/profile';
import ModelFields from './ModelFields.svelte';

const modelSelect = () => all<HTMLSelectElement>('select')[0];

const EN_WHY = "This model supports the CLI's fast mode; SoloDawn does not turn it on or off";
const ZH_WHY = '这个模型支持 CLI 自己的快速模式；SoloDawn 不会开关它';

beforeEach(() => {
  prefs.lang = 'en';
});
afterEach(closePage);

describe('fast mode indicator', () => {
  it('shows a non-interactive badge with an explanation for an explicit fast model and hides it when switching away', () => {
    const models = [
      {
        model: 'opus',
        name: 'Opus',
        efforts: ['low', 'high'],
        fast: true as const,
        tier: 'strong',
      },
      { model: 'haiku', name: 'Haiku', efforts: [], tier: 'light' },
    ];
    const draft = $state(newDraft());
    show(ModelFields, { draft, models });

    expect(all('.badge.fast')).toEqual([]);

    choose(modelSelect(), 'Opus');
    const badge = one('.badge.fast');
    expect(badge.tagName).toBe('SPAN');
    expect(all('[role="switch"], input[type="checkbox"], button')).toEqual([]);
    expect(texts('.badge.fast')).toEqual(['Fast mode']);
    expect(badge.getAttribute('title')).toBe(EN_WHY);

    prefs.lang = 'zh-CN';
    flushSync();
    expect(texts('.badge.fast')).toEqual(['快速模式']);
    expect(badge.getAttribute('title')).toBe(ZH_WHY);

    choose(modelSelect(), 'Haiku');
    expect(all('.badge.fast')).toEqual([]);
  });

  it('shows the non-interactive badge and explanation when the merged CLI default entry has fast mode', () => {
    const models = [
      {
        model: 'default',
        name: 'Default (recommended)',
        efforts: ['low', 'medium', 'high'],
        fast: true as const,
        tier: 'strong',
      },
      { model: 'haiku', name: 'Haiku', efforts: [], tier: 'light' },
    ];
    const draft = $state(newDraft());
    show(ModelFields, { draft, models });

    expect(draft.model).toBe('');
    const badge = one('.badge.fast');
    expect(badge.tagName).toBe('SPAN');
    expect(all('[role="switch"], input[type="checkbox"], button')).toEqual([]);
    expect(read(badge)).toBe('Fast mode');
    expect(badge.getAttribute('title')).toBe(EN_WHY);

    prefs.lang = 'zh-CN';
    flushSync();
    expect(read(badge)).toBe('快速模式');
    expect(badge.getAttribute('title')).toBe(ZH_WHY);

    choose(modelSelect(), 'Haiku');
    expect(all('.badge.fast')).toEqual([]);
  });
});
