//go:build windows && desktop_e2e

package desktop

import (
	"context"
	w "github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"path/filepath"
	"time"
)

const instancia = "576e7732-95c7-4ec7-bc97-bab096d5463c"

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
		case <-time.After(30 * time.Second):
			w.Quit(ctx)
		}
	}()
	w.WindowExecJS(ctx, `(async()=>{
const pausa=()=>new Promise(r=>setTimeout(r,120))
async function esperar(fn){for(let i=0;i<80;i++){const el=fn();if(el)return el;await pausa()}throw Error("Não encontrado: "+fn.toString()+" "+document.body.innerText.slice(0,350))}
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
await texto('Nenhuma operação registrada')
if(performance.getEntriesByType('resource').some(e=>e.name.includes('/api/')))throw Error('HTTP inesperado')
window.runtime.EventsEmit('ensaio-final',perfis.Valor.length?'persistiu':'criou')
}catch(e){window.runtime.EventsEmit('ensaio-final',String(e))}
})()`)
}
