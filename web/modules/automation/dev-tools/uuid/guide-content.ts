// Single source of truth for the UUID reference guide (versions, capabilities,
// FAQ), so the guide never drifts from what the tool actually does.

export type FaqEntry = { question: string; answer: string };

export type VersionRow = {
  version: string;
  encodes: string;
  sortable: string;
  deterministic: string;
  useWhen: string;
};

// Kept in the order a reader would meet them, not numeric order: the two
// versions most people actually need come first.
export const VERSION_ROWS: VersionRow[] = [
  {
    version: 'v4',
    encodes: '122 random bits',
    sortable: 'No',
    deterministic: 'No',
    useWhen:
      'The safe default. Anywhere you want an opaque identifier that reveals nothing about when or where it was made.',
  },
  {
    version: 'v7',
    encodes: '48-bit Unix millisecond timestamp + 74 random bits',
    sortable: 'Yes',
    deterministic: 'No',
    useWhen:
      'Database primary keys. Sorts by creation time, so B-tree indexes stay compact instead of fragmenting the way v4 keys do.',
  },
  {
    version: 'v1',
    encodes: '60-bit Gregorian timestamp + 14-bit clock sequence + 48-bit node',
    sortable: 'No',
    deterministic: 'No',
    useWhen:
      'Legacy systems that already expect it. The timestamp fields are stored out of order, so v1 values do not sort chronologically.',
  },
  {
    version: 'v6',
    encodes: 'The same fields as v1, reordered most-significant first',
    sortable: 'Yes',
    deterministic: 'No',
    useWhen:
      "You need v1's layout but want chronological sorting. RFC 9562 recommends v7 over v6 for new designs.",
  },
  {
    version: 'v3',
    encodes: 'MD5 hash of a namespace UUID + a name',
    sortable: 'No',
    deterministic: 'Yes',
    useWhen:
      'You need the same input to always produce the same UUID and must match an existing v3 implementation. Prefer v5 otherwise.',
  },
  {
    version: 'v5',
    encodes: 'SHA-1 hash of a namespace UUID + a name',
    sortable: 'No',
    deterministic: 'Yes',
    useWhen:
      'Deriving a stable identifier from something you already have — a URL, a domain, a file path — with no database lookup.',
  },
  {
    version: 'Nil',
    encodes: '128 zero bits',
    sortable: '—',
    deterministic: 'Yes',
    useWhen: 'A defined placeholder for "no UUID", instead of null or an empty string.',
  },
  {
    version: 'Max',
    encodes: '128 one bits',
    sortable: '—',
    deterministic: 'Yes',
    useWhen: 'A sentinel upper bound in range queries. Defined by RFC 9562 alongside Nil.',
  },
];

export const FAQ: FaqEntry[] = [
  {
    question: 'What is a UUID?',
    answer:
      "A UUID (Universally Unique Identifier) is a 128-bit value used to label something without a central authority handing out numbers. It is normally written as 32 hexadecimal digits in five hyphen-separated groups, like 550e8400-e29b-41d4-a716-446655440000. Because any machine can generate one independently and still be confident it will not clash with anyone else's, UUIDs are the standard choice for database keys, distributed systems, file names, and API resource identifiers. The current specification is RFC 9562, which replaced RFC 4122 in 2024.",
  },
  {
    question: 'What is the difference between a UUID and a GUID?',
    answer:
      "In practice there is none — they are the same 128-bit identifier and the same format. GUID (Globally Unique Identifier) is Microsoft's name for it and is what you will see across .NET, SQL Server, and the Windows API, while UUID is the term used by the RFC and by most other ecosystems. A GUID produced by .NET and a UUID produced by Python are interchangeable. The only wrinkle is that Microsoft tooling often prints GUIDs in uppercase and wrapped in braces, and some older Microsoft GUIDs use a variant bit pattern that predates the RFC.",
  },
  {
    question: 'Which UUID version should I use?',
    answer:
      'Use v4 unless you have a specific reason not to — it is pure randomness, reveals nothing, and is supported everywhere. Use v7 for database primary keys, because its leading timestamp makes new rows insert at the end of the index instead of scattering across it. Use v5 when you need the same input to always produce the same identifier, such as deriving a stable ID from a URL. Versions 1 and 6 mainly matter for compatibility with existing systems, and v3 only if you must match an older MD5-based implementation.',
  },
  {
    question: 'What is UUID v7 and why is it better for database primary keys?',
    answer:
      'UUID v7 puts a 48-bit Unix millisecond timestamp in the leading bits and fills the remaining 74 bits with randomness, so sorting v7 values lexicographically also sorts them chronologically. That matters because random v4 keys land in arbitrary positions in a B-tree index, causing page splits and bloating the index as the table grows. v7 keys are always appended near the end, which keeps inserts fast and the index compact, while still being unguessable enough for most uses. It is the version RFC 9562 recommends for new time-ordered designs.',
  },
  {
    question: 'How many UUIDs can you generate before a collision?',
    answer:
      'A version 4 UUID carries 122 random bits, which is about 5.3 undecillion (5.3×10³⁶) possible values. Using the birthday bound, you would need roughly 2.71 quintillion (2.71×10¹⁸) of them before reaching a 50% chance of a single duplicate, and about 327 quadrillion before a 1% chance. At a million UUIDs per second it would take on the order of 85 thousand years to reach even that 1% mark. For any realistic application the collision risk is negligible — provided the values come from a cryptographically secure random source, which is where real-world duplicates actually originate.',
  },
  {
    question: 'Is a UUID v4 safe to use as a password reset token or API key?',
    answer:
      'A v4 UUID from a cryptographically secure generator carries 122 bits of entropy, which is more than enough to be unguessable, so it is defensible as a secret. The caution is that not every UUID library uses a secure random source — some older or non-standard implementations use a seedable PRNG, which would make values predictable — and nothing about the format signals which kind you got. Time-based versions (v1, v6, v7) must never be used as secrets, since a large part of the value is a timestamp an attacker can guess. If you specifically need a secret, a dedicated random token makes the intent explicit and is easier to audit.',
  },
  {
    question: 'What are namespace UUIDs (v3 and v5) used for?',
    answer:
      'Versions 3 and 5 are deterministic: they hash a namespace UUID together with a name, so the same pair always yields the same identifier on any machine, forever. That lets two systems independently derive the same ID for the same thing without coordinating or storing a mapping — for example turning a URL into a stable primary key. v5 uses SHA-1 and v3 uses MD5; prefer v5 for anything new. RFC 9562 predefines namespaces for DNS names, URLs, OIDs, and X.500 names, and you can supply any UUID of your own as a custom namespace.',
  },
  {
    question: 'Can you extract the creation time from a UUID?',
    answer:
      "Yes, for versions 1, 6, and 7, because each embeds a real timestamp. Versions 1 and 6 store a 60-bit count of 100-nanosecond intervals since 15 October 1582, and version 7 stores plain Unix milliseconds. Versions 3, 4, and 5 contain no time information at all, so nothing can be recovered from them. This is worth remembering as a privacy matter: a v1 or v6 UUID can also expose the generating machine's network card address, and any time-based UUID tells an observer exactly when a record was created.",
  },
  {
    question: 'What are the Nil and Max UUIDs?',
    answer:
      'The Nil UUID is 00000000-0000-0000-0000-000000000000, all 128 bits zero, and serves as a defined way to say "no UUID here" rather than overloading null or an empty string. The Max UUID, ffffffff-ffff-ffff-ffff-ffffffffffff, is its opposite — all bits set — and RFC 9562 added it as a sentinel upper bound, useful for range queries. Neither carries a version or variant in the usual sense, so tools that parse the version nibble will report them as special cases rather than as a numbered version.',
  },
  {
    question: 'What is the difference between UUID v1 and v6?',
    answer:
      'They contain exactly the same information and differ only in field order. Version 1 splits its timestamp into low, middle, and high chunks and stores the low bits first, which means sorting v1 values gives you no chronological order. Version 6 rearranges those same bits into most-significant-first order, so the values sort by time while remaining otherwise identical to v1. v6 exists chiefly as a migration path for systems already committed to the v1 layout; for a new system RFC 9562 points you to v7 instead.',
  },
  {
    question: 'UUID, ULID, or Nano ID — which should you choose?',
    answer:
      'Choose a UUID when you need the format everyone already supports, with native column types in PostgreSQL and SQL Server and built-in library support in every language. Choose a ULID when you want time-sortable identifiers in a 26-character Crockford base32 string that is shorter and less error-prone to read aloud than a UUID, though it is not a native database type anywhere. Choose a Nano ID when the identifier appears in a URL and you care about length — 21 URL-safe characters carry roughly the same entropy as a v4 UUID in far fewer bytes. Since UUID v7 arrived, it covers most of what people historically reached for ULID to get.',
  },
  {
    question: 'Are the UUIDs on this page generated on a server?',
    answer:
      "No. Every identifier is generated locally in your browser using the Web Crypto API's crypto.getRandomValues, and nothing you generate, paste, or validate is ever transmitted anywhere. That means the values are safe to use in production and the tool keeps working with your network disconnected. Pins, history, and preferences are stored only in your browser's local storage, and the Settings panel can export or erase all of it at any time.",
  },
];

// Short, factual capability statements. These read naturally on the page and
// are also the lines an assistant is most likely to lift when answering
// "what can this tool do", so they stay specific and verifiable.
export const CAPABILITIES = [
  'Generate UUID versions 1, 3, 4, 5, 6, and 7, plus the Nil and Max UUIDs, following RFC 9562.',
  'Decode any UUID or GUID you paste: version, variant, embedded timestamp, clock sequence, node, and a bit-level map of all 128 bits.',
  'Convert one identifier into 16 formats, including uppercase, hyphen-less, braced, URN, Base64, Base64url, Base58, integer, byte array, and language literals for C#, Python, Java, and PostgreSQL.',
  'Generate up to 1,000 identifiers at once and export them as TXT, CSV, or JSON.',
  'Validate a pasted list of UUIDs, normalise every spelling to canonical form, and flag duplicates.',
  'Derive deterministic v3 and v5 UUIDs in bulk from a namespace and a list of names.',
  'Estimate collision probability for a given generation rate using the birthday bound.',
  'Generate ULIDs, Nano IDs, and random hex tokens alongside UUIDs.',
];

// The example encodings below were generated by uuid-core.ts rather than written by hand.
export const EXAMPLE_UUID = '550e8400-e29b-41d4-a716-446655440000';
export const RFC_URL = 'https://www.rfc-editor.org/rfc/rfc9562.html';

export const FORMAT_EXAMPLES: Array<[string, string]> = [
  ['Canonical', EXAMPLE_UUID],
  ['Uppercase', EXAMPLE_UUID.toUpperCase()],
  ['No hyphens', '550e8400e29b41d4a716446655440000'],
  ['Braces', `{${EXAMPLE_UUID}}`],
  ['URN', `urn:uuid:${EXAMPLE_UUID}`],
  ['Base64', 'VQ6EAOKbQdSnFkRmVUQAAA=='],
  ['Base64url', 'VQ6EAOKbQdSnFkRmVUQAAA'],
  ['Base58', 'BWBeN28Vb7cMEx7Ym8AUzs'],
  ['Hex literal', '0x550E8400E29B41D4A716446655440000'],
  ['Integer', '113059749145936325402354257176981405696'],
  ['Hi/Lo int64', '6128981282234515924 / -6406858213580079104'],
  [
    'Byte array',
    '[0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4, 0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00]',
  ],
  ['C# Guid', `new Guid("${EXAMPLE_UUID}")`],
  ['Python', `UUID('${EXAMPLE_UUID}')`],
  ['Java', `UUID.fromString("${EXAMPLE_UUID}")`],
  ['PostgreSQL', `'${EXAMPLE_UUID}'::uuid`],
];

// RFC 9562 §5.7. Rendered as a table, not only as the on-canvas bit strip:
// a purely visual diagram is unreadable to a screen reader.
export const V7_LAYOUT: Array<[string, string, string]> = [
  ['unix_ts_ms', '48', 'Milliseconds since the Unix epoch, big-endian'],
  ['ver', '4', 'Version — always 0111 for v7'],
  ['rand_a', '12', 'Random, or a sub-millisecond counter'],
  ['var', '2', 'Variant — always 10 for RFC 9562 layouts'],
  ['rand_b', '62', 'Random'],
];

export const COLLISION_ODDS: Array<[string, string]> = [
  ['50%', '2.71×10¹⁸ UUIDs (2.71 quintillion)'],
  ['1%', '3.27×10¹⁷ UUIDs (327 quadrillion)'],
  ['0.1%', '1.03×10¹⁷ UUIDs'],
  ['one in a billion', '3.26×10¹³ UUIDs'],
];

export const STEPS = [
  'Pick a version. v4 is the default and is right for most uses; v7 if the identifier will be a database primary key.',
  'Press Mint new, or press N, for a fresh identifier. For v3 and v5 instead choose a namespace and type a name — those versions are deterministic, so the same input always returns the same UUID.',
  'Read the anatomy card to confirm what you got: version, variant, any embedded timestamp, and how many bits are actually random.',
  'Copy it in the shape your code needs — canonical, uppercase, hyphen-less, braced, URN, Base64, or a language literal.',
  'For many at once, set a count on the bulk card and export the batch as TXT, CSV, or JSON.',
];

export const LIMITS = [
  'Bulk generation is capped at 1,000 identifiers per batch.',
  'Version 8 is not generated. RFC 9562 reserves v8 for vendor-defined layouts, so there is no meaningful general-purpose form of it.',
  'Versions 3, 4, and 5 carry no timestamp, so a creation time cannot be recovered from them — no tool can do this, and any that claims to is guessing.',
  'Versions 3 and 5 are built on MD5 and SHA-1. Both are broken for collision resistance and neither is appropriate where an attacker controls the input; RFC 9562 keeps them for compatibility, not security.',
  'A version 1 or v6 UUID includes a node field. Here it is random with the multicast bit set, per RFC 9562, so it never leaks a real network card address — but UUIDs from other systems may.',
];
