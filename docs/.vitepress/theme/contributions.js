import {
  WebGLRenderer,
  Scene,
  Group,
  PerspectiveCamera,
  CanvasTexture,
  SRGBColorSpace,
  Mesh,
  MeshBasicMaterial,
  PlaneGeometry,
  TorusGeometry,
  SphereGeometry,
  Vector3,
  CatmullRomCurve3,
  BufferGeometry,
  Line,
  LineBasicMaterial,
  AdditiveBlending,
  Sprite,
  SpriteMaterial,
} from 'three'

function texture(draw, size = 512) {
  const tile = document.createElement('canvas')
  tile.width = tile.height = size
  draw(tile.getContext('2d'), size)
  const map = new CanvasTexture(tile)
  map.colorSpace = SRGBColorSpace
  return map
}

function badge(item, i) {
  return texture((ctx, size) => {
    ctx.strokeStyle = ctx.fillStyle = item.color
    ctx.lineWidth = 6
    ctx.beginPath()
    ctx.roundRect(16, 16, size - 32, size - 32, 96)
    ctx.fillStyle = '#0c182b'
    ctx.fill()
    ctx.stroke()
    ctx.fillStyle = item.color
    ctx.textAlign = 'center'
    ctx.font = '600 58px Inter, sans-serif'
    ctx.fillText(['Code', 'Testing', 'Research', 'Ideas'][i], 256, 397, 425)
    ctx.strokeStyle = item.color
    ctx.lineWidth = 19
    ctx.lineJoin = ctx.lineCap = 'round'
    const symbols = [
      'M202 132L139 195L202 258 M310 132L373 195L310 258 M280 105L232 285',
      'M150 123H362V266H150Z M150 166H362 M189 123L218 166 M263 123L292 166 M227 193L280 218L227 244Z',
      'M185 116H326 M221 116V182L170 258Q165 274 184 274H328Q347 274 342 258L291 182V116 M199 217H313',
      'M224 243C224 214 183 211 183 163C183 68 329 68 329 163C329 211 288 214 288 243Z M229 278H283',
    ]
    ctx.stroke(new Path2D(symbols[i]))
  })
}

export function createScene(canvas, topics, logo) {
  const renderer = new WebGLRenderer({ canvas, alpha: true, antialias: true })
  const scene = new Scene()
  const camera = new PerspectiveCamera(38, 1, 0.1, 50)
  camera.position.z = 12
  const group = new Group()
  scene.add(group)
  const glow = texture((ctx, size) => {
    const center = size / 2
    const light = ctx.createRadialGradient(center, center, 0, center, center, center)
    light.addColorStop(0, '#ffffffcc')
    light.addColorStop(0.24, '#ffffff55')
    light.addColorStop(1, '#ffffff00')
    ctx.fillStyle = light
    ctx.fillRect(0, 0, size, size)
  }, 128)
  function halo(parent, color, size) {
    const sprite = new Sprite(
      new SpriteMaterial({
        map: glow,
        color,
        blending: AdditiveBlending,
        depthWrite: false,
        opacity: 0.7,
      }),
    )
    sprite.scale.setScalar(size)
    parent.add(sprite)
    return sprite
  }
  const rings = [1.32, 1.53, 1.78].map((radius, i) => {
    const ring = new Mesh(
      new TorusGeometry(radius, 0.012, 8, 160),
      new MeshBasicMaterial({ color: ['#78ddff', '#436fcd', '#345997'][i] }),
    )
    group.add(ring)
    return ring
  })
  const center = new Group()
  group.add(center)
  halo(center, '#1488ff', 5)
  const logoImage = new Image()
  const mark = new Mesh(new PlaneGeometry(1.95, 1.8), new MeshBasicMaterial({ transparent: true }))
  center.add(mark)
  logoImage.onload = () => {
    mark.material.map = texture((ctx) => ctx.drawImage(logoImage, 0, 0, 512, 512))
    mark.material.needsUpdate = true
    mark.position.z = 0.6
    render()
  }
  logoImage.src = logo

  const corners = [
    [-2.65, 2.5, 0.4],
    [2.65, 2.5, -0.6],
    [-2.65, -2.5, -0.6],
    [2.65, -2.5, 0.4],
  ]
  const beadGeometry = new SphereGeometry(0.044, 10, 8)
  const tiles = topics.map((item, i) => {
    const origin = new Vector3(...corners[i])
    const tile = new Group()
    const face = new Mesh(
      new PlaneGeometry(1.78, 1.78),
      new MeshBasicMaterial({ map: badge(item, i), transparent: true }),
    )
    face.position.z = 0.08
    tile.add(face)
    for (let layer = 1; layer <= 4; layer++) {
      const back = face.clone()
      back.position.z -= layer * 0.035
      tile.add(back)
    }
    group.add(tile)
    const light = halo(tile, item.color, 3.8)
    light.position.z = -0.16
    const curve = new CatmullRomCurve3([
      new Vector3(origin.x * 0.78, origin.y * 0.78, origin.z - 0.05),
      new Vector3(origin.x * 0.72, origin.y * 0.28, 1.3),
      new Vector3(origin.x * 0.32, origin.y * 0.4, -0.4),
      new Vector3(0, 0, 0),
    ])
    const strand = new Line(
      new BufferGeometry().setFromPoints(curve.getPoints(70)),
      new LineBasicMaterial({ color: item.color, transparent: true, opacity: 0.65 }),
    )
    group.add(strand)
    const packets = Array.from({ length: 10 }, (_, j) => {
      const particle = new Mesh(beadGeometry, new MeshBasicMaterial({ color: item.color }))
      particle.scale.setScalar(j === 0 ? 1.9 : 1 - j * 0.08)
      if (!j) halo(particle, item.color, 0.55)
      group.add(particle)
      return particle
    })
    return { tile, origin, curve, packets, light, strand }
  })
  let frame = 0,
    elapsed = 0,
    last = 0,
    active = -1,
    running = false
  function render(now) {
    if (now && last) elapsed += Math.min(0.05, (now - last) / 1000)
    if (now) last = now
    group.rotation.y = Math.sin(elapsed * 0.54) * 0.17
    group.rotation.x = Math.cos(elapsed * 0.47) * 0.08
    rings.forEach((ring, i) => {
      ring.rotation.set(0.45 + i * 0.38, elapsed * (0.38 + i * 0.12) + i, 0.6 * i)
    })
    tiles.forEach(({ tile, origin, curve, packets, light, strand }, i) => {
      const focused = active === i
      tile.position.copy(origin)
      tile.position.y += 0.14 * Math.sin(elapsed * 1.2 + i)
      tile.rotation.set(0.1 * Math.sin(elapsed + i), -origin.x * 0.1, 0.04 * Math.sin(elapsed * 0.8 + i))
      tile.scale.setScalar(focused ? 1.12 : 1)
      light.material.opacity = focused ? 1 : 0.46
      strand.material.opacity = focused ? 1 : 0.52
      packets.forEach((p, j) => {
        const t = (elapsed * 0.31 + i * 0.24 + 1 - j * 0.014) % 1
        curve.getPoint(t, p.position)
        p.visible = t < 0.85
      })
    })
    renderer.render(scene, camera)
    if (now && running) frame = requestAnimationFrame(render)
  }
  function resize() {
    renderer.setSize(
      Math.min(1200, canvas.clientWidth * devicePixelRatio),
      Math.min(1200, canvas.clientHeight * devicePixelRatio),
      false,
    )
    render()
  }
  const observer = new ResizeObserver(resize)
  observer.observe(canvas)
  return {
    update(play, index) {
      active = index
      if (running !== play) {
        running = play
        cancelAnimationFrame(frame)
        last = 0
        if (play) frame = requestAnimationFrame(render)
      }
      render()
    },
    dispose() {
      cancelAnimationFrame(frame)
      logoImage.onload = null
      observer.disconnect()
      scene.traverse((obj) => {
        obj.geometry?.dispose()
        obj.material?.map?.dispose()
        obj.material?.dispose()
      })
      renderer.dispose()
    },
  }
}
