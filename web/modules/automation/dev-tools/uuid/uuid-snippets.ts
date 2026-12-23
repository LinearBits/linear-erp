import type { CodeLanguage } from '../shared/code-languages';
import {
  createUuidGenerator,
  uuidV4,
  type UuidGenerator,
  type UuidVersion,
} from './uuid-core';

export function formatTimestamp(ms: number) {
  if (!Number.isFinite(ms) || Math.abs(ms) > 8640000000000000) return 'out of range';
  const iso = new Date(ms).toISOString();
  return `${iso.slice(0, 10)} ${iso.slice(11, 23)} UTC`;
}

export type BulkOptions = { upper: boolean; hyphens: boolean; braces: boolean; quotes: boolean };

export function formatBulkLine(uuid: string, options: BulkOptions) {
  let value = options.hyphens ? uuid : uuid.replace(/-/g, '');
  if (options.upper) value = value.toUpperCase();
  if (options.braces) value = `{${value}}`;
  if (options.quotes) value = `"${value}"`;
  return value;
}

export function mintBulk(
  version: UuidVersion,
  count: number,
  instance: UuidGenerator = createUuidGenerator(),
): string[] {
  const generator =
    version === 'v1'
      ? instance.uuidV1
      : version === 'v6'
        ? instance.uuidV6
        : version === 'v7'
          ? instance.uuidV7
          : uuidV4;
  return Array.from({ length: count }, () => generator());
}

export function codeFor(language: CodeLanguage, version: UuidVersion, uuid: string) {
  const sample = uuid;
  const ns = 'NAMESPACE_DNS';
  if (language === 'Python') {
    if (version === 'v1') return `import uuid\n\nvalue = uuid.uuid1()\nprint(value)  # ${sample}`;
    if (version === 'v3')
      return `import uuid\n\nvalue = uuid.uuid3(uuid.${ns}, "example.com")\nprint(value)  # ${sample}`;
    if (version === 'v5')
      return `import uuid\n\nvalue = uuid.uuid5(uuid.${ns}, "example.com")\nprint(value)  # ${sample}`;
    if (version === 'v6')
      return `import uuid  # Python 3.14+\n\nvalue = uuid.uuid6()\nprint(value)  # ${sample}`;
    if (version === 'v7')
      return `import uuid  # Python 3.14+\n\nvalue = uuid.uuid7()\nprint(value)  # ${sample}`;
    if (version === 'nil')
      return `import uuid\n\nvalue = uuid.UUID(int=0)\nprint(value)  # ${sample}`;
    if (version === 'max')
      return `import uuid\n\nvalue = uuid.UUID(int=(1 << 128) - 1)\nprint(value)  # ${sample}`;
    return `import uuid\n\nvalue = uuid.uuid4()\nprint(value)  # ${sample}`;
  }
  if (language === 'Go') {
    const call =
      version === 'v1'
        ? 'uuid.NewUUID()'
        : version === 'v3'
          ? `uuid.NewMD5(uuid.NameSpaceDNS, []byte("example.com")), error(nil)`
          : version === 'v5'
            ? `uuid.NewSHA1(uuid.NameSpaceDNS, []byte("example.com")), error(nil)`
            : version === 'v6'
              ? 'uuid.NewV6()'
              : version === 'v7'
                ? 'uuid.NewV7()'
                : version === 'nil'
                  ? 'uuid.Nil, error(nil)'
                  : version === 'max'
                    ? 'uuid.Max, error(nil)'
                    : 'uuid.NewRandom()';
    return `// github.com/google/uuid\nvalue, err := ${call}\nif err != nil { panic(err) }\nfmt.Println(value)\n// ${sample}`;
  }
  if (language === 'Rust') {
    const call =
      version === 'v1'
        ? 'Uuid::now_v1(&[1, 2, 3, 4, 5, 6])'
        : version === 'v3'
          ? `Uuid::new_v3(&Uuid::NAMESPACE_DNS, b"example.com")`
          : version === 'v5'
            ? `Uuid::new_v5(&Uuid::NAMESPACE_DNS, b"example.com")`
            : version === 'v6'
              ? 'Uuid::now_v6(&[1, 2, 3, 4, 5, 6])'
              : version === 'v7'
                ? 'Uuid::now_v7()'
                : version === 'nil'
                  ? 'Uuid::nil()'
                  : version === 'max'
                    ? 'Uuid::max()'
                    : 'Uuid::new_v4()';
    return `// uuid = { version = "1", features = ["v1", "v4", "v5", "v6", "v7"] }\nlet value = ${call};\nprintln!("{value}");\n// ${sample}`;
  }
  if (language === 'PHP') {
    const call =
      version === 'v1'
        ? 'Uuid::uuid1()'
        : version === 'v3'
          ? `Uuid::uuid3(Uuid::NAMESPACE_DNS, 'example.com')`
          : version === 'v5'
            ? `Uuid::uuid5(Uuid::NAMESPACE_DNS, 'example.com')`
            : version === 'v6'
              ? 'Uuid::uuid6()'
              : version === 'v7'
                ? 'Uuid::uuid7()'
                : version === 'nil'
                  ? 'Uuid::fromString(Uuid::NIL)'
                  : version === 'max'
                    ? 'Uuid::fromString(Uuid::MAX)'
                    : 'Uuid::uuid4()';
    return `use Ramsey\\Uuid\\Uuid;\n\n$value = ${call};\necho $value->toString();\n// ${sample}`;
  }
  if (language === 'Java') {
    if (version === 'v4')
      return `UUID value = UUID.randomUUID();\nSystem.out.println(value);\n// ${sample}`;
    if (version === 'v3')
      return `byte[] name = "example.com".getBytes(StandardCharsets.UTF_8);\nUUID value = UUID.nameUUIDFromBytes(name);\nSystem.out.println(value);\n// ${sample}`;
    if (version === 'nil')
      return `UUID value = new UUID(0L, 0L);\nSystem.out.println(value);\n// ${sample}`;
    if (version === 'max')
      return `UUID value = new UUID(-1L, -1L);\nSystem.out.println(value);\n// ${sample}`;
    const call =
      version === 'v1'
        ? 'UuidCreator.getTimeBased()'
        : version === 'v5'
          ? `UuidCreator.getNameBasedSha1(UuidNamespace.NAMESPACE_DNS, "example.com")`
          : version === 'v6'
            ? 'UuidCreator.getTimeOrdered()'
            : 'UuidCreator.getTimeOrderedEpoch()';
    return `// com.github.f4b6a3:uuid-creator\nUUID value = ${call};\nSystem.out.println(value);\n// ${sample}`;
  }
  if (language === 'C#') {
    if (version === 'v7')
      return `var value = Guid.CreateVersion7(); // .NET 9+\nConsole.WriteLine(value);\n// ${sample}`;
    if (version === 'nil')
      return `var value = Guid.Empty;\nConsole.WriteLine(value);\n// ${sample}`;
    if (version === 'max')
      return `var value = Guid.AllBitsSet; // .NET 9+\nConsole.WriteLine(value);\n// ${sample}`;
    if (version === 'v4')
      return `var value = Guid.NewGuid();\nConsole.WriteLine(value);\n// ${sample}`;
    return `// UUIDNext package covers v1/v3/v5/v6/v7\nvar value = UuidNext.NewDatabaseFriendly(Database.PostgreSql);\nConsole.WriteLine(value);\n// ${sample}`;
  }
  if (language === 'SQL') {
    if (version === 'v7')
      return `-- PostgreSQL 18+\nSELECT uuidv7();\n-- MySQL 8: UUID() is version 1\n-- ${sample}`;
    if (version === 'v1')
      return `-- MySQL\nSELECT UUID();\n-- SQL Server: NEWSEQUENTIALID() in a DEFAULT\n-- ${sample}`;
    return `-- PostgreSQL\nSELECT gen_random_uuid();\n-- SQL Server\nSELECT NEWID();\n-- ${sample}`;
  }
  if (version === 'v4')
    return `const value = crypto.randomUUID();\nconsole.log(value);\n// ${sample}`;
  if (version === 'nil') return `import { NIL } from "uuid";\n\nconsole.log(NIL);\n// ${sample}`;
  if (version === 'max') return `import { MAX } from "uuid";\n\nconsole.log(MAX);\n// ${sample}`;
  const call =
    version === 'v3'
      ? `v3("example.com", v3.DNS)`
      : version === 'v5'
        ? `v5("example.com", v5.DNS)`
        : `${version}()`;
  return `import { ${version} } from "uuid";\n\nconst value = ${call};\nconsole.log(value);\n// ${sample}`;
}
