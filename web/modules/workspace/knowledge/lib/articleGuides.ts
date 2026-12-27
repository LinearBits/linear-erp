import { KEPT_BY, owner, reviewDay, type ArticleTemplate } from './articleParts';

export const GUIDE_ARTICLES: readonly ArticleTemplate[] = [
  {
    id: 'article-how-to',
    title: 'How-to guide',
    when: 'One task, done the same way every time',
    category: 'guide',
    payload: {
      title: 'How to {{task}}',
      category: 'How-to',
      content: `Use this guide when you need to {{task}}. It takes about {{duration}}.

## Before you start

- You need: [[tools, papers or access]]
- Make sure that: [[what must be true first]]

## Steps

1. [[First step: start with a verb, one action per step]]
2. [[Second step]]
3. [[Third step]]

## How to know it worked

You should see [[the result]].

## If something goes wrong

- [[What people often see]]: [[what to do]]
- Still stuck? Ask {{owner}}.

${KEPT_BY}`,
    },
    variables: [
      { key: 'task', label: 'The task', placeholder: 'close the till at night' },
      {
        key: 'duration',
        label: 'How long it takes',
        placeholder: '10 minutes',
        options: [
          { value: '5 minutes' },
          { value: '10 minutes' },
          { value: '30 minutes' },
          { value: 'one hour' },
        ],
      },
      owner,
      reviewDay,
    ],
  },
  {
    id: 'article-troubleshooting',
    title: 'Troubleshooting',
    when: 'Something breaks and people need to fix it quickly',
    category: 'guide',
    payload: {
      title: '{{thing}}: what to do when it does not work',
      category: 'Troubleshooting',
      content: `Start at the top. The most common causes come first.

## First, check these

- [ ] Is it switched on and plugged in?
- [ ] Is the network working for other things?
- [ ] Did anything change today, such as an update or a move?

## It does not start

1. [[What to try first]]
2. [[What to try next]]

## It shows an error

- **[[Exact words of the message]]**: [[what it means and what to do]]
- **[[Another message]]**: [[what to do]]

## It is slow or stops halfway

1. [[What to try]]

## Do not do this

- [[An action that makes it worse]]

## Ask for help

If none of this works, contact {{helper}}. Tell them what you tried and send a photo of the screen.

${KEPT_BY}`,
    },
    variables: [
      { key: 'thing', label: 'What breaks', placeholder: 'Receipt printer' },
      { key: 'helper', label: 'Who to contact', placeholder: 'IT support, extension 14' },
      owner,
      reviewDay,
    ],
  },
  {
    id: 'article-faq',
    title: 'Questions and answers',
    when: 'The same questions keep coming',
    category: 'guide',
    payload: {
      title: '{{topic}}: questions and answers',
      category: 'FAQ',
      content: `Short answers to what {{audience}} ask us most.

## [[The question people ask most?]]

[[Answer in the first sentence. Add one line of detail if it helps.]]

## [[Second question?]]

[[Answer]]

## [[Third question?]]

[[Answer]]

## [[A question about price or time?]]

[[Answer]]

## My question is not here

Ask {{owner}}. We add the answer here for the next person.

${KEPT_BY}`,
    },
    variables: [
      { key: 'topic', label: 'Topic', placeholder: 'Returns and refunds' },
      {
        key: 'audience',
        label: 'Who asks',
        placeholder: 'customers',
        options: [{ value: 'customers' }, { value: 'colleagues' }, { value: 'suppliers' }],
      },
      owner,
      reviewDay,
    ],
  },
  {
    id: 'article-product-sheet',
    title: 'Product knowledge',
    when: 'Staff need to explain a product well',
    category: 'guide',
    payload: {
      title: '{{product}}: what to know',
      category: 'Products',
      content: `**In one sentence:** {{product}} is for [[who]] who want [[what]].

## What makes it good

- [[First reason, in the customer’s words]]
- [[Second reason]]
- [[Third reason]]

## Facts

- Sizes and colors: [[list]]
- Material: [[material]]
- Warranty: [[length and what it covers]]
- Care: [[how to clean or store it]]

## Questions customers ask

- **[[Question]]** [[Answer]]
- **[[Question]]** [[Answer]]

## Goes well with

- [[Product and why]]

## When to suggest something else

Offer [[another product]] if the customer [[situation]].

${KEPT_BY}`,
    },
    variables: [
      { key: 'product', label: 'Product', placeholder: 'Oak side table' },
      owner,
      reviewDay,
    ],
  },
];
