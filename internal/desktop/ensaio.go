//go:build windows && desktop_e2e

package desktop

import (
	"context"
	"github.com/pedroluc-cpu/migratex/internal/api"
	w "github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"path/filepath"
	"time"
)

const instancia = "576e7732-95c7-4ec7-bc97-bab096d5463c"

// O ensaio usa apenas o arquivo do perfil temporário e dispensa o seletor nativo.
func (d *Servicos) EnsaioStudio() api.Resposta {
	if os.Getenv("MIGRATEX_STUDIO_E2E") != "1" {
		return api.Resposta{Codigo: 204}
	}
	return d.s.ImportarBackup(filepath.Join(os.Getenv("LOCALAPPDATA"), "exemplo.sql"))
}
func aoCarregar(ctx context.Context) {
	fim := make(chan struct{})
	w.EventsOnce(ctx, "ensaio-final", func(dados ...interface{}) {
		if len(dados) == 1 {
			if texto, ok := dados[0].(string); ok {
				os.WriteFile(filepath.Join(os.Getenv("LOCALAPPDATA"), "resultado.txt"), []byte(texto), 0600)
			}
		}
		close(fim)
		go w.Quit(ctx)
	})
	go func() {
		select {
		case <-fim:
			return
		case <-time.After(80 * time.Second):
			w.Quit(ctx)
		}
	}()
	w.WindowExecJS(ctx, `(async()=>{
const pausa=()=>new Promise(r=>setTimeout(r,120))
async function esperar(fn){for(let i=0;i<220;i++){const el=fn();if(el)return el;await pausa()}throw Error("Não encontrado: "+fn.toString()+" "+document.body.innerText.slice(-1150))}
const texto=t=>esperar(()=>Array.from(document.querySelectorAll('button,span,a,h1,h2')).find(e=>e.offsetWidth&&e.textContent.trim()===t))
try{
await texto("Visão geral")
const servico=window.go.desktop.Servicos
const perfis=await servico.ListarConexoes()
document.querySelector('nav a[href="#/conexoes"]').click()
await texto('Nova conexão')
if(!perfis.Valor.length){
(await texto('Nova conexão')).click()
for(const [campo,valor] of Object.entries({Nome:'Laboratorio',Host:'127.0.0.1',Usuario:'teste',Banco:'isolado',Senha:'somente-teste'})){
const input=await esperar(()=>document.querySelector('input[name="'+campo+'"]'))
Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,valor)
input.dispatchEvent(new Event('input',{bubbles:true}))
}
(await texto('Salvar conexão')).click()
}
await texto("Não testada")
const lista=await servico.ListarConexoes()
if(lista.Valor.length!==1||JSON.stringify(lista).includes('somente-teste'))throw Error("Cadastro incorreto")
const tema=document.querySelector('[data-tema]').dataset.tema
document.querySelector('[title="Alternar tema"]').click()
await esperar(()=>document.querySelector('[data-tema]').dataset.tema!==tema)
document.querySelector('nav a[href="#/ajustes"]').click()
;(await texto('Criar backup')).click()
await esperar(()=>document.body.innerText.includes('Backup criado em'))
document.querySelector('nav a[href="#/"]').click()
const antes=await servico.ListaStudio()
if(!antes.Valor.length)await texto('Nenhuma operação registrada')
const importado=perfis.Valor.length?null:await servico.EnsaioStudio()
document.querySelector('nav a[href="#/studio"]').click()
await texto("Database Migration Studio")
if(importado?.Codigo===202){
await esperar(()=>document.body.innerText.includes("Validação parcial"))
;(await texto('Restaurar em isolamento')).click()
const campo=await esperar(()=>document.querySelector('[role="dialog"] input'))
Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(campo,importado.Valor.ID)
campo.dispatchEvent(new Event("input",{bubbles:true}))
;(await esperar(()=>Array.from(document.querySelectorAll('[role="dialog"] button')).find(el=>el.textContent.includes("Restaurar em isolamento")&&!el.disabled))).click()
}
if(antes.Valor.length||importado?.Codigo===202){
await esperar(()=>document.body.innerText.includes("clientes_ensaio"))
await esperar(()=>document.body.innerText.includes('Objetos por categoria')||document.body.innerText.includes('Reconectar')&&document.body.innerText.includes('Error:'))
if(!document.body.innerText.includes('Objetos por categoria'))throw Error(document.body.innerText.slice(-1050))
if(antes.Valor.length){
const op=antes.Valor.find(o=>o.Tipo==='restaurar-backup'&&o.Estado==='Completed')
try{
const escolher=nome=>esperar(()=>Array.from(document.querySelectorAll('[role="button"]')).find(e=>e.offsetWidth&&e.textContent.includes(nome)))
;(await escolher('Tabela')).click()
;(await escolher('clientes_ensaio')).click()
await esperar(()=>document.body.innerText.includes('742819'))
const inventario=await servico.Inspecionar(op.ID,{Acao:'inventario'})
if(!inventario.Valor?.Objetos.some(o=>o.Nome==='clientes_ensaio'))throw Error("Falha ao renovar o inventário")
const negado=await servico.Inspecionar(op.ID,{Acao:'remover',Confirmacao:'errada'})
if(negado.Codigo!==400)throw Error("Confirmação ignorada")
}finally{
const removido=await servico.Inspecionar(op.ID,{Acao:'remover',Confirmacao:op.ID})
if(removido.Valor!=='Removed')throw Error('Falha na remoção de teste')
}
}
}
if(performance.getEntriesByType('resource').some(e=>e.name.includes('/api/')))throw Error('HTTP inesperado')
window.runtime.EventsEmit('ensaio-final',perfis.Valor.length?'persistiu':'criou')
}catch(e){window.runtime.EventsEmit('ensaio-final',String(e))}
})()`)
}
