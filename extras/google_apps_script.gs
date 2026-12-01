/**
 * Google Apps Script — Webhook para gravar senha atual e historico do Wi-Fi QR Rotator
 * Layout 100% compativel com o painel "Senha Atual" (A1:D7 + QR em C3:D7) e aba "Historico".
 *
 * COMO USAR (1 minuto):
 * 1. Abra sua planilha no Google Sheets.
 * 2. Menu: Extensoes -> Apps Script.
 * 3. Cole este codigo (opcionalmente defina SECRET_TOKEN).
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

    // --- 1. Aba "Senha Atual" ---
    let atual = ss.getSheetByName("Senha Atual");
    if (!atual) {
      atual = ss.insertSheet("Senha Atual");
      atual.setColumnWidth(1, 170);
      atual.setColumnWidth(2, 220);
      atual.setColumnWidth(3, 120);
      atual.setColumnWidth(4, 120);
      atual.setRowHeight(1, 34);
      atual.setRowHeight(3, 34);

      atual.getRange("A1:D1").merge()
        .setValue("WI-FI CLIENTES — SENHA ATUAL E QR CODE")
        .setBackground("#006B4F").setFontColor("#FFFFFF")
        .setFontWeight("bold").setFontSize(12)
        .setHorizontalAlignment("center").setVerticalAlignment("middle");

      atual.getRange("A2:A7").setValues([
        ["Rede (SSID)"],
        ["Senha Atual"],
        ["Última Troca"],
        ["Semana (ISO)"],
        ["Formato"],
        ["Status"]
      ]).setBackground("#F2F5F3").setFontWeight("bold");

      atual.getRange("B3").setBackground("#FFF2CC").setFontWeight("bold").setFontSize(13).setFontColor("#7F4F00");
      atual.getRange("B6").setValue("Rotação automática");
      atual.getRange("B7").setValue("Ativo (ZTE SSID Isolado)");

      atual.getRange("C2:D2").merge()
        .setValue("QR Code (aponte a câmera)")
        .setBackground("#E8F3EE").setFontWeight("bold")
        .setHorizontalAlignment("center");

      atual.getRange("C3:D7").merge()
        .setFormula('=IMAGE("https://api.qrserver.com/v1/create-qr-code/?size=250x250&data=" & ENCODEURL("WIFI:T:WPA;S:" & B2 & ";P:" & B3 & ";;"))')
        .setHorizontalAlignment("center").setVerticalAlignment("middle");

      atual.getRange("A2:D7").setBorder(true, true, true, true, true, true, "#D5DFD9", SpreadsheetApp.BorderStyle.SOLID);
    }

    // Atualiza B2:B5 preservando B6, B7 e o QR Code em C3:D7
    atual.getRange("B2:B5").setValues([
      [data.ssid || ""],
      [data.password || ""],
      [data.datetime || ""],
      [data.iso_week || ""]
    ]);

    // --- 2. Aba "Historico" ---
    let hist = ss.getSheetByName("Historico");
    if (!hist) {
      hist = ss.insertSheet("Historico");
      hist.appendRow(["Data/Hora", "Semana ISO", "Rede (SSID)", "Senha", "Status", "Motivo"]);
      hist.getRange("A1:F1")
        .setBackground("#006B4F").setFontColor("#FFFFFF").setFontWeight("bold");
      hist.setFrozenRows(1);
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
