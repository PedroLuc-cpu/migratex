import { createTheme, useMediaQuery } from "@mui/material";
import type {} from "@mui/x-data-grid/themeAugmentation";
import { useMemo, useState } from "react";
export type Preferencia = "sistema" | "claro" | "escuro";
export function useTema() {
  const [preferencia, definir] = useState<Preferencia>(() => {
    const t = localStorage.getItem("tema");
    return t === "claro" || t === "escuro" ? t : "sistema";
  });
  const sistema = useMediaQuery("(prefers-color-scheme: dark)");
  const escuro = preferencia === "sistema" ? sistema : preferencia === "escuro";
  function selecionar(t: Preferencia) {
    localStorage.setItem("tema", t);
    definir(t);
  }
  return {
    escuro,
    preferencia,
    selecionar,
    estilo: useMemo(() => criarTema(escuro), [escuro]),
  };
}
function criarTema(d: boolean) {
  const fundo = d ? "#10191f" : "#f6f8fa",
    papel = d ? "#172329" : "#fff",
    linha = d ? "#3b505a" : "#dae2e8",
    tinta = d ? "#f2f7fa" : "#172a34",
    fraco = d ? "#b4c6d0" : "#516370",
    acento = d ? "#73e1ce" : "#036963",
    atencao = d ? "#ffcd84" : "#895006";
  const tema = createTheme({
    palette: {
      mode: d ? "dark" : "light",
      background: { default: fundo, paper: papel },
      divider: linha,
      text: { primary: tinta, secondary: fraco },
      primary: { main: acento },
      error: { main: d ? "#ffaaa3" : "#b32332" },
      warning: { main: atencao },
      success: { main: d ? "#78e2b2" : "#14744b" },
      info: { main: d ? "#92ceff" : "#155fa5" },
      DataGrid: { bg: papel, headerBg: fundo },
    },
    typography: {
      fontFamily: "Inter Variable, sans-serif",
      fontSize: 13,
      h1: { fontSize: 24, fontWeight: 680, letterSpacing: "-.035em" },
      h2: { fontSize: 17, fontWeight: 650 },
      h3: { fontSize: 14, fontWeight: 640 },
      body1: { fontSize: 14, lineHeight: 1.55 },
      body2: { fontSize: 13 },
      button: { textTransform: "none", fontWeight: 600 },
    },
    shape: { borderRadius: 7 },
  });
  return createTheme(tema, {
    components: {
      MuiCssBaseline: {
        styleOverrides: {
          body: {
            "--bg": fundo,
            "--papel": papel,
            "--tinta": tinta,
            "--fraco": fraco,
            "--linha": linha,
            "--acento": acento,
            "--atencao": atencao,
            "--suave": d ? "#194440" : "#def3ef",
            fontVariantNumeric: "tabular-nums",
            colorScheme: d ? "dark" : "light",
          },
          h1: tema.typography.h1,
          h2: tema.typography.h2,
          h3: tema.typography.h3,
          ":focus-visible:not(input)": {
            outline: "2px solid " + acento,
            outlineOffset: 2,
          },
        },
      },
      MuiButton: {
        defaultProps: { disableElevation: true },
        styleOverrides: { root: { minHeight: 34, whiteSpace: "nowrap" } },
      },
      MuiIconButton: { defaultProps: { size: "small" } },
      MuiTooltip: { defaultProps: { arrow: true, enterDelay: 400 } },
      MuiFormControl: { defaultProps: { size: "small" } },
      MuiTextField: { defaultProps: { size: "small", variant: "outlined" } },
      MuiSelect: { defaultProps: { size: "small" } },
      MuiPaper: { styleOverrides: { root: { backgroundImage: "none" } } },
      MuiCard: { defaultProps: { variant: "outlined" } },
      MuiDialog: {
        defaultProps: { fullWidth: true, maxWidth: "sm" },
        styleOverrides: { paper: { borderRadius: 12 } },
      },
      MuiDialogTitle: {
        styleOverrides: { root: { fontSize: 18, fontWeight: 650 } },
      },
      MuiDialogActions: {
        styleOverrides: {
          root: { padding: "14px 24px", flexWrap: "wrap", rowGap: 8 },
        },
      },
      MuiChip: {
        defaultProps: { size: "small", variant: "outlined" },
        styleOverrides: { root: { fontWeight: 580 } },
      },
      MuiTable: { defaultProps: { size: "small" } },
      MuiTableCell: {
        styleOverrides: {
          root: { padding: "10px 12px", whiteSpace: "nowrap" },
          head: { background: fundo, color: fraco, fontWeight: 620 },
        },
      },
      MuiDataGrid: {
        defaultProps: { density: "compact", disableRowSelectionOnClick: true },
        styleOverrides: { root: { borderColor: linha } },
      },
      MuiAlert: {
        styleOverrides: { root: { marginBlock: 8, overflowWrap: "anywhere" } },
      },
      MuiSnackbar: { defaultProps: { autoHideDuration: 4500 } },
      MuiAccordion: {
        defaultProps: { disableGutters: true, elevation: 0 },
        styleOverrides: {
          root: {
            borderBottom: "1px solid " + linha,
            "&:before": { display: "none" },
          },
        },
      },
      MuiAccordionSummary: {
        styleOverrides: { root: { fontWeight: 570, paddingInline: 8 } },
      },
      MuiTabs: {
        defaultProps: { variant: "scrollable", scrollButtons: "auto" },
      },
      MuiTab: { styleOverrides: { root: { minHeight: 42, minWidth: 72 } } },
      MuiAppBar: { defaultProps: { color: "inherit", elevation: 0 } },
      MuiDrawer: {
        styleOverrides: { paper: { width: 218, paddingInline: 12 } },
      },
    },
  });
}
