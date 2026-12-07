export function isTurnPhrase(transcript){
  return ['howest','how west','ho west'].includes(transcript.toLowerCase().replace(/[^a-z\s]/g,'').trim().replace(/\s+/g,' '));
}

export function flightVoice(button,status,onTurn){
  const Recognition=globalThis.SpeechRecognition||globalThis.webkitSpeechRecognition;
  const supported=globalThis.isSecureContext&&Recognition&&'processLocally' in Recognition.prototype&&typeof Recognition.available==='function';
  let allowed=false, attempt=null;
  button.hidden=!supported;
  button.disabled=true;

  function finish(current,message=''){
    if(attempt!==current)return;
    attempt=null;
    clearTimeout(current.timeout);
    button.textContent='Zeg Howest';
    status.textContent=message;
  }

  button.onclick=async()=>{
    if(!allowed||!supported)return;
    if(attempt){
      const current=attempt;
      finish(current);
      current.recognition?.abort();
      return;
    }
    const current=attempt={};
    button.textContent='Stop luisteren';
    status.textContent='Lokale spraakherkenning voorbereiden…';
    try{
      let preferred;
      for(const lang of ['nl-NL','en-US']){
        const options={langs:[lang],processLocally:true};
        const available=await Recognition.available(options);
        if(attempt!==current)return;
        if(available==='available'){preferred={lang,options};break;}
        if(!preferred&&available==='downloadable')preferred={lang,options,download:true};
      }
      if(!preferred||(preferred.download&&(typeof Recognition.install!=='function'||!await Recognition.install(preferred.options)))){
        finish(current,'Geen lokaal taalpakket beschikbaar. Druk op H om te keren.');
        return;
      }
      if(attempt!==current)return;
      const recognition=current.recognition=new Recognition();
      recognition.processLocally=true;
      recognition.lang=preferred.lang;
      recognition.maxAlternatives=3;
      recognition.onresult=event=>{
        if(attempt!==current)return;
        const matched=Array.from(event.results[event.resultIndex]||[]).some(item=>isTurnPhrase(item.transcript));
        finish(current,matched?'':'Geen Howest herkend. Probeer opnieuw of druk op H.');
        if(matched&&allowed)onTurn();
        recognition.abort();
      };
      recognition.onerror=()=>finish(current,'Microfoon of taalherkenning niet beschikbaar. Druk op H om te keren.');
      recognition.onend=()=>finish(current,'Geen Howest herkend. Probeer opnieuw of druk op H.');
      recognition.start();
      status.textContent='Luistert lokaal. Zeg Howest.';
      current.timeout=setTimeout(()=>{
        finish(current,'Geen Howest herkend. Probeer opnieuw of druk op H.');
        recognition.abort();
      },5000);
    }catch{finish(current,'Lokale spraakherkenning niet beschikbaar. Druk op H om te keren.');}
  };

  return enabled=>{
    allowed=enabled;
    button.disabled=!allowed||!supported;
    if(!allowed&&attempt){
      const current=attempt;
      finish(current);
      current.recognition?.abort();
    }
  };
}
