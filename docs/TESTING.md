# 🧪 VRIN — Guía de Prueba Local

Guía paso a paso para probar VRIN localmente desde cero.

---

## 📋 Prerrequisitos

```bash
# Verificar Go
go version  # Necesita Go 1.25+

# Verificar Git
git version

# Verificar ProtonVPN CLI
protonvpn-cli --version || protonvpn --version
```

## 🔧 Paso 1: Compilar

```bash
cd ~/sources/virtualRandomIpNetwork

# Compilar el binario
make build

# Verificar que compila
./build/vrin --help

# Deberías ver:
#   VRIN — Virtual Random IP Network
#   Usage: vrin [command]
```

## ✅ Paso 2: Ejecutar Tests

```bash
# Tests unitarios
make test

# Tests con detector de race conditions
make test-race

# Tests verbose
make test-v

# Ver cobertura
make test-coverage
```

**Esperado:** Todos los tests pasan (22+ tests).

## ⚙️ Paso 3: Inicializar Configuración

```bash
# Inicializar config por defecto
./build/vrin config init

# Ver configuración
./build/vrin config show

# La config se guarda en ~/.vrin/config.yaml
cat ~/.vrin/config.yaml
```

## 🚀 Paso 4: Iniciar VRIN (Requiere root)

> **⚠️ Importante:** VRIN necesita `sudo` para crear interfaces TUN y configurar NAT.

```bash
# Iniciar en modo verbose
sudo ./build/vrin start --verbose

# Esto hará:
#   1. Crear interface virtual vrin0 en 10.200.0.0/24
#   2. Iniciar servidor DHCP
#   3. Configurar NAT
#   4. Conectar a ProtonVPN
#   5. Iniciar rotación automática de IP
#   6. Monitorear cambios de IP

# Para salir: Ctrl+C
```

### Verificación rápida

En otra terminal, mientras VRIN corre:

```bash
# Verificar interface TUN
ip addr show vrin0

# Verificar conectividad virtual
ping -c 2 10.200.0.1

# Ver estado de VPN
./build/vrin status

# Forzar rotación de IP
./build/vrin rotate
```

## 🛑 Paso 5: Detener VRIN

```bash
# Detener desde otra terminal
sudo ./build/vrin stop

# O Ctrl+C en la terminal donde corre
```

## 🔄 Paso 6: Probar Rotación Manual

```bash
# Rotación única
./build/vrin rotate

# Rotación cada 5 minutos (configurado en ~/.vrin/config.yaml)
# Iniciar con rotación automática
sudo ./build/vrin start
```

## 🐚 Paso 7: Probar Script Standalone

```bash
# Rotación única con script
./scripts/proton-rotate.sh --single

# Loop cada 60 segundos con servidor aleatorio
./scripts/proton-rotate.sh --loop 60 --random

# Monitorear cambios de IP
./scripts/proton-rotate.sh --loop 120 --monitor
```

## 🏗️ Paso 8: Cross-Compilation

```bash
# Compilar para todas las plataformas
make build-all

# Ver binarios generados
ls -la build/

# Deberías ver:
#   vrin-linux-amd64
#   vrin-linux-arm64
#   vrin-darwin-amd64
#   vrin-darwin-arm64
#   vrin-windows-amd64.exe
```

## 📝 Configuración Avanzada

Editar `~/.vrin/config.yaml`:

```yaml
network:
  subnet: "10.200.0.0/24"        # Subred virtual
  interface_name: "vrin0"         # Nombre de interface
  dhcp_range:
    start: "10.200.0.10"          # Inicio pool DHCP
    end: "10.200.0.100"           # Fin pool DHCP

vpn:
  rotation:
    enabled: true
    interval: 5m                  # Cada 5 minutos
    random_server: true           # Servidor aleatorio
    countries:                    # Países específicos
      - CH
      - NL
      - IS
```

## 📊 Diagnóstico de Problemas

| Problema | Causa probable | Solución |
|---|---|---|
| `permission denied` | Falta sudo | Ejecutar con `sudo` |
| `TUN interface creation failed` | Falta módulo tun | `sudo modprobe tun` |
| `NAT setup failed` | Falta iptables | `sudo apt install iptables` |
| `ProtonVPN CLI not found` | No instalado | `sudo pip install protonvpn-cli` |
| `no available IP in DHCP pool` | Pool lleno | Aumentar rango en config |
| `Connection refused` | VPN no conectada | Verificar credenciales ProtonVPN |

## 🔍 Verificación Final

```bash
# Checklist de verificación
echo "=== VRIN Checklist ==="

echo -n "✓ Build: "
./build/vrin --version 2>/dev/null && echo "OK" || echo "FAIL"

echo -n "✓ Tests: "
go test -count=1 ./... >/dev/null 2>&1 && echo "OK" || echo "FAIL"

echo -n "✓ Config: "
[ -f ~/.vrin/config.yaml ] && echo "OK" || echo "FAIL"

echo -n "✓ ProteonVPN: "
which protonvpn-cli 2>/dev/null || which protonvpn 2>/dev/null || echo "NOT FOUND"

echo -n "✓ TUN Module: "
lsmod | grep -q tun 2>/dev/null && echo "OK" || echo "NOT LOADED (sudo modprobe tun)"
```

---

> 💡 **Tips:**
> - Corre `vrin --verbose` para ver logs detallados
> - Usa `vrin status` en otra terminal para monitorear
> - La rotación automática respeta los términos de ProtonVPN
> - Para desarrollo, `make run` compila y ejecuta con sudo automáticamente
