---
name: add-dsl-field
description: Segment DSL'ine yeni bir attribute alanı, operatör, olay türü ya da mod eklerken (ör. "gender alanı ekle", "refund olayı ekle") dokunulacak yerlerin listesi. Katalog, doğrulama, SQL derleyici, Türkçe açıklama, testler ve LLM şeması birlikte değişmezse alan yarım kalır.
---

# DSL'e alan eklemek

Segment DSL'i `internal/segment` paketindedir. LLM yalnızca bu DSL'i üretir; SQL'i doğrulanmış
DSL'den derleyici üretir. Bu yüzden yeni bir alan her katmana ayrı ayrı eklenir. Sırayla git,
her adımda önce testi yaz (TDD).

## Checklist

1. **Karar.** Alan neden gerekli, değer aralığı ne? `docs/decisions.md` sonuna (ve `DECISIONS.md` dizinine bir satır) bir sonraki `Dn`
   numarasıyla yaz; tasarım dokümanı §9.4 kataloğu tablosunu güncelle.
2. **Veri.** Alanın kolonu yoksa yeni bir migration (`migrations/000N_*.up.sql` + `.down.sql`;
   uygulanmış migration düzenlenmez; adımlar `add-migration` skill'inde). Seed (`internal/seed/customers.go`) alan için gerçekçi
   veri üretsin; yoksa oracle testi bir şey kanıtlamaz.
3. **Katalog.** `internal/segment/catalog.go`: `Field*` / `Event*` sabiti, `fields` haritası
   (operatörler, değer türü, aralık ya da izinli değerler), `fieldOrder` / `eventOrder`.
4. **Doğrulama.** `internal/segment/rules.go`: yeni bir değer türü gerekiyorsa kuralı ekle.
   Test: `rules_test.go` tablosuna geçerli ve geçersiz satırlar (yanlış tip, sınır dışı,
   bilinmeyen değer).
5. **Derleyici.** `internal/segment/compile.go`: kolon adı yalnızca sabitten girer, değer yalnızca
   `b.arg(...)` ile `$n` olarak. `now()` yazma; zaman `$1` (`as_of`) ve `$2` (yerel tarih).
   Gün içeren bir süre `make_interval(hours => $n::int * 24)` ile yazılır, `days =>` ile değil:
   takvim günü oturumun saat dilimine göre çıkarılır ve yaz saati geçişinde 1 saat kayar
   (`TestAudience_EventWindowIgnoresSessionDST`).
   Test: `compile_test.go`'daki `coverage` listesine alanı ekle (`TestCompile_ValuesNeverAppearInSQL`).
6. **Açıklama.** `internal/segment/data/describe_tr.json`'a şablon, `testdata/describe_cases.json`'a
   vaka. Türkçe metin yalnızca bu veri dosyalarında durur; kod dosyaları ASCII.
7. **Oracle.** `internal/repository/audience_oracle_test.go`: değerlendiriciye alanı tanımından
   (SQL'e bakmadan) ekle ve `oracleSegments()`'e alanı kullanan bir segment koy.
8. **LLM.** `internal/llm/schemas/segment.json`'daki enum'lar (`field`, `op`, `event`, `mode`);
   yeni bir değer türü gerekiyorsa `attribute.value`'nun `anyOf`'u. Şema kurallarını
   `TestSchemas_StructuredOutputRules` denetler (union ≤ 16). Segment prompt'u katalogdan
   kendiliğinden kurulur (`internal/llm/prompts.go`); prompt değişeceği için
   `SegmentPromptVersion`'ı artır ve `TestPrompts_DoNotChangeWithoutVersionBump`'taki özeti
   güncelle. Alan bir örnek brief'i ilgilendiriyorsa `internal/llm/fake/data/demo_briefs.json`
   ve `scenarios.json`'u güncelle.
9. **Doğrula.** `make test`; seed ya da compose değiştiyse `make smoke`.

## Unutulan adımı yakalayan testler

- `TestDescribe_EveryCatalogEntryHasTemplate`: katalogdaki her alan/operatör, olay ve mod için
  `describe_tr.json`'da şablon arar; eksik olanı adıyla söyler.
- `TestAudience_MatchesInMemoryEvaluator`: oracle yeni alanı bilmiyorsa ya da derleyici yanlış
  SQL üretiyorsa sayılar tutmaz.
- `TestSegmentSchema_EnumsMatchCatalog`: şemadaki enum'lar katalogla aynı değilse düşer.
- `TestSegmentSystemPrompt_ListsWholeCatalog`: prompt katalogdaki her alanı, operatörü ve
  aralığı içermiyorsa düşer.
- `TestSQL_DoesNotUseDatabaseClock`: `internal/segment` dahil SQL'de veritabanı saati kullanılırsa düşer.
