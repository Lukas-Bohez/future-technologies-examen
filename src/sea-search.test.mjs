import assert from 'node:assert/strict';
import {test} from 'node:test';
import {SEARCH_SITES} from './coast.mjs';
import {advanceScoutSearch,startScoutSearch} from './sea-search.mjs';

test('De verkenner bevestigt een fles pas na meerdere camerawaarnemingen',()=>{
  for(const site of SEARCH_SITES){
    const search=startScoutSearch(site);
    advanceScoutSearch(search,.05,.05,false,()=>0);
    assert.equal(search.Hint,'');
    for(let i=2;i<=300&&!search.Hint;i++)advanceScoutSearch(search,.05,i*.05,false,()=>0);
    assert.equal(search.Hint,site.sector);
    assert.ok(search.ScoutX<site.x,'de camera ziet de fles vóór de drone voorbijvliegt');
  }
});

test('Een doel achter de verkenner geeft geen hint en bij regen vliegt hij terug',()=>{
  const search={...startScoutSearch(SEARCH_SITES[0]),ScoutX:8,visibleFor:.3};
  advanceScoutSearch(search,.1,1,false,()=>0);
  assert.equal(search.Hint,'');
  assert.equal(search.visibleFor,0);
  const before=search.ScoutX;
  advanceScoutSearch(search,.1,1.1,true,()=>0);
  assert.ok(search.ScoutX<before);
  assert.equal(search.Hint,'');
});
