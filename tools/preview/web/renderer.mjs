const namespace = 'http://www.w3.org/2000/svg';

export function render(container,layout,view) {
  const {height:canvasHeight,rowHeight,showGrid=false} = view;
  if ((canvasHeight===undefined)===(rowHeight===undefined)) {
    throw new RangeError('请指定 height 或 rowHeight 中的一项。');
  }
  const size = rowHeight===undefined ? canvasHeight : rowHeight;
  if (!Number.isFinite(size) || size<=0) {
    throw new RangeError('height 或 rowHeight 必须是正数。');
  }
  if (!Number.isSafeInteger(layout.rows) || layout.rows<1) {
    throw new RangeError('网格行数必须是正整数。');
  }
  const cell = rowHeight ?? canvasHeight/layout.rows;
  const make = (tag,attributes) => {
    const element = container.ownerDocument.createElementNS(namespace,tag);
    for (const [name,value] of Object.entries(attributes)) element.setAttribute(name,value);
    return element;
  };
  const points = new Map(layout.points.map(point=>[point.id,point]));
  const adjacency = new Map(layout.points.map(point=>[point.id,0]));
  for (const [a,b] of layout.segments) {
    adjacency.set(a,adjacency.get(a)+1);
    adjacency.set(b,adjacency.get(b)+1);
  }
  const { columns } = layout;
  if (!Number.isSafeInteger(columns) || columns<1) {
    throw new RangeError('网格列数必须是正整数。');
  }
  const width = columns*cell;
  const height = canvasHeight ?? layout.rows*cell;
  const svg = make('svg',{
    class:'grid-layout',role:'group','aria-label':'方格布局',
    width,height,viewBox:`0 0 ${width} ${height}`,overflow:'visible',
  });

  if (showGrid) {
    // Anchor the original coordinate system when CSS extends the background.
    svg.setAttribute('preserveAspectRatio','xMinYMin meet');
    svg.setAttribute('class','grid-layout grid-lined');
    svg.setAttribute('style',`--grid-cell: ${cell}px`);
  }

  const nodes = make('g',{class:'grid-nodes'});
  for (const node of layout.nodes) {
    const nodeGroup = make('g',{class:'grid-node','data-node-id':node.id});
    nodeGroup.append(make('rect',{
      class:'grid-node-shape',x:node.column*cell,y:node.row*cell,width:node.width*cell,height:cell,
    }));
    const label = make('text',{
      class:'grid-node-label',x:(node.column+node.width/2)*cell,y:(node.row+0.5)*cell,
      'text-anchor':'middle','dominant-baseline':'central',
    });
    label.textContent = node.label;
    nodeGroup.append(label);
    nodes.append(nodeGroup);
  }
  svg.append(nodes);

  const wires = make('g',{class:'grid-wires','aria-hidden':'true'});
  const gap = Math.min(4,cell/4);
  const rectangles = layout.nodes.map(node=>({
    left:node.column*cell,right:(node.column+node.width)*cell,
    top:node.row*cell,bottom:(node.row+1)*cell,
  }));
  const segments = layout.segments.map(([first,second])=>{
    const a = points.get(first);
    const b = points.get(second);
    return {x1:a.column*cell,x2:b.column*cell,
      y1:a.row*cell,y2:b.row*cell,vertical:a.column===b.column};
  });
  const horizontals = segments.filter(segment=>!segment.vertical);
  const crossings = new Map();
  for (const vertical of segments.filter(segment=>segment.vertical)) {
    for (const horizontal of horizontals) {
      const x = vertical.x1;
      const y = horizontal.y1;
      // Ports and junctions are segment endpoints. Only a through-crossing
      // has the intersection in the interior of both segments.
      if (y<=Math.min(vertical.y1,vertical.y2) || y>=Math.max(vertical.y1,vertical.y2) ||
          x<=Math.min(horizontal.x1,horizontal.x2) || x>=Math.max(horizontal.x1,horizontal.x2)) continue;
      if (!crossings.has(vertical)) crossings.set(vertical,[]);
      crossings.get(vertical).push([y-gap,y+gap]);
    }
  }
  for (const segment of segments) {
    const {x1,x2,y1,y2,vertical} = segment;
    const axis = vertical ? [y1,y2] : [x1,x2];
    const start = Math.min(...axis);
    const end = Math.max(...axis);
    const gaps = crossings.get(segment) ?? [];
    for (const {left,right,top,bottom} of rectangles) {
      if (vertical && x1>left && x1<right) gaps.push([top,bottom]);
      if (!vertical && y1>top && y1<bottom) gaps.push([left,right]);
    }
    for (const [from,to] of visibleIntervals(start,end,gaps)) {
      wires.append(make('line',{
        class:'grid-segment',
        x1:vertical?x1:from,x2:vertical?x1:to,
        y1:vertical?from:y1,y2:vertical?to:y1,
      }));
    }
  }
  const ports = new Set(layout.nodes.flatMap(node=>node.portPointIds??[]));
  for (const point of layout.points) {
    const isPort = ports.has(point.id);
    if (!isPort && adjacency.get(point.id)<3) continue;
    const x = point.column*cell;
    const y = point.row*cell;
    if (!isPort && rectangles.some(({left,right,top,bottom})=>x>left&&x<right&&y>top&&y<bottom)) continue;
    wires.append(make('circle',{class:isPort?'grid-port':'grid-junction',cx:x,cy:y,r:Math.min(3,cell/5)}));
  }
  svg.append(wires);
  container.replaceChildren(svg);
}

function* visibleIntervals(start,end,gaps) {
  let cursor = start;
  for (const [from,to] of gaps.sort((a,b)=>a[0]-b[0])) {
    if (to<=cursor) continue;
    if (from>=end) break;
    if (from>cursor) yield [cursor,from];
    cursor = Math.min(end,to);
    if (cursor===end) return;
  }
  if (cursor<end) yield [cursor,end];
}
