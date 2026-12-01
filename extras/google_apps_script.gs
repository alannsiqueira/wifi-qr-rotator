/**
 * Google Apps Script — Webhook para gravar senha atual e historico do Wi-Fi QR Rotator
 *
 * COMO USAR (1 minuto):
 * 1. Abra sua planilha no Google Sheets.
 * 2. Menu: Extensoes -> Apps Script.
 * 3. Cole este codigo, opcionalmente defina SECRET_TOKEN (mesmo token no app).
 * 4. Clique em Implantar -> Nova implantacao -> Tipo: App da Web.
 *    - Executar como: Eu (sua conta)
 *    - Quem pode acessar: Qualquer pessoa
 * 5. Copie a URL gerada (https://script.google.com/macros/s/.../exec) e cole no Wi-Fi QR Rotator.
 */

const SECRET_TOKEN = ""; // Opcional: defina uma senha secreta aqui e no campo Token do app

function doPost(e) {
  try {
    const data = JSON.parse(e.postData.contents || "{}");
    if (SECRET_TOKEN && data.token !== SECRET_TOKEN) {
      return ContentService.createTextOutput("UNAUTHORIZED").setMimeType(ContentService.MimeType.TEXT);
    }

    const ss = SpreadsheetApp.getActiveSpreadsheet();

    // Aba "Senha Atual"
    let atual = ss.getSheetByName("Senha Atual");
    if (!atual) {
      atual = ss.insertSheet("Senha Atual");
      atual.getRange("A1:B6").setValues([
        ["Campo", "Valor"],
        ["Rede (SSID)", ""],
        ["Senha Atual", ""],
        ["Atualizado em", ""],
        ["Semana / Turno", ""],
        ["QR Code", '']
      ]);
    }
    atual.getRange("B2:B5").setValues([
      [data.ssid || ""],
      [data.password || ""],
      [data.datetime || ""],
      [(data.iso_week || "") + (data.slot ? " (" + data.slot + ")" : "")]
    ]);
    atual.getRange("B6").setFormula(
      '=IMAGE("https://api.qrserver.com/v1/create-qr-code/?size=250x250&data=" & ENCODEURL("WIFI:T:WPA;S:" & B2 & ";P:" & B3 & ";;"))'
    );

    // Aba "Historico"
    let hist = ss.getSheetByName("Historico");
    if (!hist) {
      hist = ss.insertSheet("Historico");
      hist.appendRow(["Data/Hora", "Semana ISO", "Rede (SSID)", "Senha", "Status", "Motivo"]);
    }
    hist.appendRow([
      data.datetime || "",
      data.iso_week || "",
      data.ssid || "",
      data.password || "",
      data.status || "Trocada",
      data.reason || ""
    ]);

    return ContentService.createTextOutput("OK").setMimeType(ContentService.MimeType.TEXT);
  } catch (err) {
    return ContentService.createTextOutput("ERROR: " + err.message).setMimeType(ContentService.MimeType.TEXT);
  }
}
