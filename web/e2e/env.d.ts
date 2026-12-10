// Playwright testleri Node'da calisir; @types/node eklemeden yalnizca
// kullanilan process.env tanimlanir.
declare const process: { env: Record<string, string | undefined> }
