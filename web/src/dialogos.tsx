import { useState, type ReactNode, type FormEventHandler } from "react";
import {
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  IconButton,
  InputAdornment,
  Tooltip,
  type TextFieldProps,
  Stack,
} from "@mui/material";
import { Eye, EyeOff, X } from "lucide-react";
export function CampoSenha(props: TextFieldProps) {
  const [visivel, mostrar] = useState(false);
  const titulo = visivel ? "Ocultar valor" : "Mostrar valor",
    Icone = visivel ? EyeOff : Eye;
  return (
    <TextField
      {...props}
      type={visivel ? "text" : "password"}
      slotProps={{
        input: {
          endAdornment: (
            <InputAdornment position="end">
              <Tooltip title={titulo}>
                <IconButton
                  disabled={props.disabled}
                  aria-label={titulo}
                  aria-pressed={visivel}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => mostrar(!visivel)}
                >
                  <Icone size={17} />
                </IconButton>
              </Tooltip>
            </InputAdornment>
          ),
        },
      }}
    />
  );
}
function Descarte({
  voltar,
  descartar,
}: {
  voltar: () => void;
  descartar: () => void;
}) {
  return (
    <Dialog open maxWidth="xs" onClose={voltar}>
      <DialogTitle>Descartar alterações?</DialogTitle>
      <DialogContent>
        Os dados editados nesta conexão serão perdidos.
      </DialogContent>
      <DialogActions>
        <Button autoFocus onClick={voltar}>
          Continuar editando
        </Button>
        <Button color="error" onClick={descartar}>
          Descartar alterações
        </Button>
      </DialogActions>
    </Dialog>
  );
}
export function DialogoFormulario({
  titulo,
  alterado,
  ocupado,
  fechar,
  enviar,
  children,
  acoes,
}: {
  titulo: string;
  alterado: boolean;
  ocupado: boolean;
  fechar: () => void;
  enviar: FormEventHandler<HTMLFormElement>;
  children: ReactNode;
  acoes: ReactNode;
}) {
  const [aviso, avisar] = useState(false);
  function sair() {
    if (!ocupado) {
      if (alterado) avisar(true);
      else fechar();
    }
  }
  return (
    <Dialog
      open
      onClose={sair}
      slotProps={{
        paper: {
          sx: {
            width: 680,
            maxHeight: "calc(100dvh - 24px)",
            maxWidth: "calc(100% - 32px)",
            m: 2,
          },
        },
      }}
    >
      <Stack
        component="form"
        noValidate
        onSubmit={enviar}
        aria-busy={ocupado}
        sx={{ minHeight: 0 }}
      >
        <DialogTitle sx={{ display: "flex", justifyContent: "space-between" }}>
          {titulo}
          <Tooltip title="Fechar">
            <IconButton aria-label="Fechar" disabled={ocupado} onClick={sair}>
              <X size={18} />
            </IconButton>
          </Tooltip>
        </DialogTitle>
        <DialogContent
          dividers
          sx={{ "@media(max-height:650px)": { py: 1.25 } }}
        >
          {children}
        </DialogContent>
        <DialogActions>
          <Button disabled={ocupado} onClick={sair}>
            Cancelar
          </Button>
          {acoes}
        </DialogActions>
      </Stack>
      {aviso && <Descarte voltar={() => avisar(false)} descartar={fechar} />}
    </Dialog>
  );
}
