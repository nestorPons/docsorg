# DocsOrg

**Sistema agéntico para organizar la documentación.**

DocsOrg es una herramienta independiente escrita en Go que mantiene una
base de conocimiento de cada repositorio. Su objetivo es evitar que un
agente de programación tenga que leer grandes cantidades de
documentación para entender cómo funciona una aplicación.

DocsOrg combina documentación mantenida por el equipo, análisis
estructural del código, búsqueda textual y recuperación semántica.
Expone el conocimiento mediante una CLI y un servidor MCP para que
agentes como OpenCode puedan consultar únicamente el contexto relevante
para cada tarea.

> **Principio fundamental:** el repositorio y su código son la fuente de
> verdad. DocsOrg organiza y facilita el acceso al conocimiento; no
> sustituye al código ni debe inventar cómo funciona la aplicación.

## Objetivos

-   Funcionar desde el primer día de un proyecto, incluso si el
    repositorio todavía no contiene código.
-   Acompañar el desarrollo y actualizar el conocimiento conforme
    evoluciona la aplicación.
-   Ser independiente del ordenador, sistema operativo, editor y agente
    LLM.
-   Mantener los datos de conocimiento dentro del propio repositorio.
-   Reducir el contexto que necesita consumir el LLM mediante
    recuperación selectiva.
-   Evitar generar documentación redundante por cada fase o tarea.
-   Permitir búsquedas exactas, estructurales y semánticas.
-   No requerir servicios remotos ni cuentas externas para el
    funcionamiento básico.
-   Ser incremental: procesar solamente los archivos que hayan cambiado.

## No objetivos

-   No es un gestor de proyectos ni un sistema de seguimiento de tareas.
-   No es un sustituto de Git.
-   No debe enviar código o documentación a servicios externos por
    defecto.
-   No debe regenerar toda la documentación en cada consulta.
-   No debe modificar código fuente automáticamente.
-   No debe considerar que un plan o una especificación ya está
    implementado.

## Decisiones tecnológicas iniciales

  Área                    Decisión
  ----------------------- ----------------------------------------------
  Lenguaje                Go
  Persistencia            SQLite
  Búsqueda textual        SQLite FTS5
  Búsqueda vectorial      sqlite-vec, mediante una capa desacoplada
  Interfaz de agente      MCP
  Interfaz humana         CLI
  Configuración           YAML
  Documentación legible   Markdown
  Control de cambios      Git y hashes de archivos
  Embeddings              Proveedor intercambiable, inicialmente local

Las dependencias concretas y sus versiones se decidirán durante la
implementación. La integración vectorial debe quedar aislada para poder
sustituir `sqlite-vec` si aparecen incompatibilidades de plataforma o
mantenimiento.

## Conceptos y funcionamiento

DocsOrg tiene dos flujos separados: **construcción/actualización del
conocimiento** y **consulta del conocimiento**.

### 1. Inicializar un repositorio

``` bash
docsorg init
```

Crea la estructura y configuración de DocsOrg. Debe funcionar aunque el
proyecto esté vacío.

Además registra el servidor MCP en `opencode.json` del proyecto
(`mcp.servers.docsorg`). La fusión es conservadora: preserva el resto de
la configuración, no duplica la entrada y **no reescribe** `.jsonc` ni
ficheros inválidos (en ese caso indica cómo añadirla a mano). Usa
`-no-opencode` para omitirlo.

Estructura prevista (DB-first):

``` text
my-project/
├── AGENTS.md
├── README.md
├── opencode.json         # MCP docsorg (generado/actualizado por init)
├── src/
└── .docsorg/
    ├── config.yaml
    ├── manifest.json
    ├── knowledge.db        # fuente: documentos + índices derivados
    └── generated/
        └── code-map.json   # derivado y reconstruible
```

La documentación vive en `knowledge.db`, no en un árbol de ficheros
`.md`. El contenido se crea con `docsorg doc set` o con las herramientas
MCP. `generated/` contiene resultados derivados del análisis del código
y se ignora en Git.

### Ubicación y dos tipos de documentación

Todo el estado de DocsOrg es **local al proyecto**: configuración y base
de conocimiento viven en `mi-proyecto/.docsorg/`, por lo que se pueden
versionar, exportar o mover junto con el repositorio. DocsOrg **no
escribe fuera del proyecto** (la ruta de la BD se valida: relativa y sin
escapar de `.docsorg/`).

Se distinguen dos tipos de documentación:

-   **Documentación de proyecto** (equipo y agentes LLM): vive en
    `.docsorg/knowledge.db` y se consulta con `docsorg` o MCP. Es la que
    se optimiza para búsqueda exacta y bajo coste en tokens.
-   **Documentación de usuario** (personas): **no** se escribe en
    Markdown. Se produce como **PDF con imágenes y diagramas** de los
    flujos, dentro del proyecto (p. ej. `docs/usuario/`). DocsOrg **no**
    los genera: se producen bajo demanda y se guardan en el proyecto. La
    base de conocimiento no los indexa, para no mezclar públicos ni
    formatos.

### 2. Definir el proyecto antes de programar

Desde el inicio se pueden documentar:

-   Propósito y alcance de la aplicación.
-   Usuarios y casos de uso.
-   Módulos previstos.
-   Arquitectura acordada.
-   Entidades y relaciones previstas.
-   Flujos de negocio.
-   Decisiones técnicas y alternativas descartadas.
-   Riesgos y cuestiones pendientes.

DocsOrg debe distinguir claramente entre:

-   `planned`: previsto o especificado.
-   `implemented`: comprobado en el código.
-   `deprecated`: ya no vigente.
-   `unknown`: todavía no determinado.

Una especificación no se debe presentar como una funcionalidad
implementada.

### 3. Analizar el código

El indexador inspecciona el repositorio respetando exclusiones y límites
de tamaño. Detecta, cuando sea posible:

-   Lenguajes y tecnologías.
-   Directorios y archivos relevantes.
-   Símbolos: clases, funciones, métodos, interfaces y tipos.
-   Importaciones y dependencias.
-   Rutas y endpoints cuando exista un analizador específico.
-   Modelos, migraciones y relaciones cuando exista un analizador
    específico.
-   Referencias entre símbolos cuando puedan determinarse con
    fiabilidad.

El análisis debe ser progresivo. Se comienza con un inventario genérico
y se añaden analizadores específicos por lenguaje o framework. No se
debe fingir que un análisis basado únicamente en expresiones regulares
comprende completamente un lenguaje.

### 4. Crear fragmentos e índices

Los documentos y elementos estructurales se dividen en fragmentos con
límites semánticos razonables. Cada fragmento conserva metadatos:

-   Proyecto y tipo de contenido.
-   Ruta de origen.
-   Símbolo o sección, si corresponde.
-   Lenguaje o framework, si se conoce.
-   Estado (`planned`, `implemented`, etc.).
-   Hash y fecha de indexación.
-   Identificador estable.

Se mantienen dos vías de recuperación:

1.  **FTS5:** nombres exactos, identificadores, términos y texto.
2.  **Vectorial:** consultas por significado mediante embeddings.

La búsqueda híbrida combina ambas señales y elimina duplicados. Los
resultados deben incluir ruta, sección y fragmento para que el agente
pueda abrir la fuente original.

### 5. Consultar desde un agente

DocsOrg expone herramientas MCP sobre la base de conocimiento. Las de
lectura permiten recuperar información acotada:

-   `search_knowledge`: búsqueda híbrida (con filtros por documento/tipo).
-   `list_documents`: catálogo ligero (id, título, secciones, tamaño).
-   `get_document`: recuperar un documento de la base.
-   `get_section`: recuperar **solo** una sección concreta.
-   `get_symbol`: consultar un símbolo detectado en el código.
-   `get_project_overview`: resumen breve del proyecto.
-   `get_related_context`: contexto relacionado.

Y de escritura controlada (solo base de datos, nunca comandos ni código):

-   `write_document`: crear o actualizar un documento.
-   `write_log`: registrar un log de trabajo (tipo `logs`).
-   `delete_document`: eliminar un documento.

Las herramientas deben devolver resultados acotados, con límites
configurables de fragmentos y caracteres/tokens aproximados. No deben
devolver la base de datos completa ni todo el contenido por defecto.

La CLI debe ofrecer capacidades equivalentes para diagnóstico y uso
manual.

## Instalación y uso

``` bash
# Compilar el binario
go build -o docsorg ./cmd/docsorg

# Inicializar DocsOrg en un proyecto (crea la BD con documentos semilla)
docsorg init --name "Mi Proyecto" --description "..."

# Documentación (DB-first): listar, ver, crear/editar y borrar
docsorg doc list
docsorg doc show project
docsorg doc set project --from project.md   # o `--from -` / stdin
docsorg doc rm obsolete

# Registrar logs de trabajo en la BD (tipo logs; no se crean .md)
docsorg log add --from -
docsorg log list

# Importar Markdown existente (una sola vez)
docsorg import docs/
# Importar y borrar las fuentes ya guardadas en la BD
docsorg import -consume docs/

# Derivar índices: símbolos de código, FTS5 y embeddings
docsorg index

# Buscar
docsorg search "flujo de autenticación"
docsorg search -limit 5 "tokens"

# Estado y diagnóstico
docsorg status
docsorg scan
docsorg doctor

# Reconstruir los índices desde las fuentes
docsorg rebuild

# Servidor MCP (consumible por agentes como OpenCode)
docsorg mcp
```

### Adoptar un proyecto ya iniciado

Si el proyecto ya tiene documentación y logs en Markdown, se migran a la
base en una sola pasada:

``` bash
docsorg import -dry-run docs/     # previsualiza ids y tipos, sin escribir
docsorg import -consume docs/     # importa y borra las fuentes ya guardadas
docsorg index
```

Reglas de la importación:

-   `-consume` elimina cada fichero **solo después** de guardarlo
    correctamente en `knowledge.db`. Si falla la escritura, el fichero se
    conserva.
-   Nunca borra `README.md`, `AGENTS.md`, `CLAUDE.md` ni `GEMINI.md`, ni
    archivos de directorios excluidos (`node_modules`, `vendor`, `dist`,
    `build`, `.git`, `.docsorg`, ...).
-   Los `.md` bajo un directorio `log/` o `logs/` se guardan como
    `logs/<ruta>` y aparecen en `docsorg log list`.
-   El resto se guarda con el id de su ruta sin extensión:
    `docs/arquitectura.md` → `docs/arquitectura`.
-   Las rutas relativas se resuelven contra la raíz del proyecto y no se
    permite importar ficheros fuera de ella.
-   Los directorios que quedan vacíos se eliminan. Git conserva el
    historial de los ficheros borrados.

La configuración vive en `.docsorg/config.yaml`. Para activar la búsqueda
vectorial, define un proveedor local:

``` yaml
embedding:
    provider: hashing   # proveedor local determinista, sin descargas
    dimension: 256
```

### Integración con agentes (MCP)

`docsorg init` ya deja el servidor registrado en el `opencode.json` del
proyecto. Para hacerlo a mano, en OpenCode V2 el servidor va bajo
`mcp.servers` (sin `enabled`; se usa `disabled` para desactivarlo) y
`cwd` omitido resuelve al workspace, así que el mismo fichero sirve en
cualquier checkout:

``` json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "docsorg": {
        "type": "local",
        "command": ["docsorg", "mcp"],
        "protocol": "legacy"
      }
    }
  }
}
```

Equivalente por CLI, desde la raíz del proyecto:

``` bash
opencode mcp add docsorg -- docsorg mcp
opencode mcp list          # ✓ docsorg connected
```

`protocol: "legacy"` evita el sondeo de la revisión 2026-07-28, que
DocsOrg todavía no implementa. El agente debe trabajar así:
`list_documents` → `search_knowledge` →
`get_section`, y citar la fuente (`documento > sección`). No necesita
leer ficheros `.md` ni cargar documentos completos.

## Comandos

``` bash
docsorg init                 # Inicializa DocsOrg, siembra la BD y registra el MCP
docsorg scan                 # Inventaría archivos y detecta cambios
docsorg index                # Deriva símbolos de código, FTS5 y embeddings
docsorg update               # Alias de index
docsorg doc list             # Lista documentos (id, título, secciones, tamaño)
docsorg doc show <id>        # Muestra un documento (o --section)
docsorg doc set <id>         # Crea/actualiza un documento desde fichero o stdin
docsorg doc rm <id>          # Elimina un documento
docsorg log add              # Registra un log en la BD (tipo logs)
docsorg log list             # Lista los logs
docsorg import <path>        # Importa Markdown (-consume borra las fuentes)
docsorg search "auth flow"   # Busca conocimiento (textual o híbrido)
docsorg status               # Muestra el estado de la base de conocimiento
docsorg doctor               # Comprueba configuración y dependencias (solo lectura)
docsorg mcp                  # Inicia el servidor MCP por stdio
docsorg rebuild              # Re-deriva los índices desde la BD y el código
```

`scan`, `index` y `update` son incrementales. `rebuild` re-deriva todos
los datos derivados (chunks, FTS5, embeddings y símbolos) desde la base
de conocimiento y el código, sin borrar los documentos.

Los flags pueden escribirse antes o después del argumento posicional:
`docsorg doc show docs/spec --section "…"` y
`docsorg import docs/ -consume` funcionan igual que con los flags
delante.

## SQLite y búsqueda vectorial

SQLite será el almacenamiento local, no un servidor. FTS5 proporciona
búsqueda textual y filtros mediante metadatos.

La búsqueda vectorial requiere embeddings: vectores numéricos que
representan el contenido semántico de cada fragmento. El mismo modelo
debe utilizarse para indexar y consultar, o debe existir una estrategia
explícita de compatibilidad entre modelos.

Principios:

-   La generación de embeddings nunca debe ejecutarse en cada consulta
    de forma innecesaria.
-   Solo se generan embeddings para fragmentos nuevos o modificados.
-   La búsqueda textual debe funcionar aunque la búsqueda vectorial esté
    desactivada.
-   El proveedor de embeddings debe ser intercambiable.
-   El modelo y su versión se guardan en los metadatos del índice.
-   Si cambia el modelo, DocsOrg debe detectar que los vectores
    existentes no son compatibles y solicitar una reindexación
    vectorial.
-   No se debe descargar un modelo ni acceder a Internet
    silenciosamente.
-   La primera versión debe permitir usar un proveedor local
    configurable.

## Portabilidad y Git

La información propia del proyecto debe vivir dentro de `.docsorg/`. No
debe depender de rutas absolutas ni de directorios personales.

Política con el modelo DB-first:

  Contenido                      Git
  ------------------------------ ------------------------------------
  `config.yaml`                  Incluir
  `manifest.json`                Incluir
  `knowledge.db`                 Incluir (fuente de la documentación)
  `generated/`                   Ignorar (derivado y reconstruible)
  Modelos descargados y cachés   No incluir

La base de conocimiento se versiona para que clonar el repositorio
conserve la documentación. Los índices internos (FTS5, embeddings y
símbolos) se reconstruyen con `docsorg rebuild`.

## Rendimiento y consumo de recursos

-   No se generan embeddings durante la escritura normal del código.
-   No se indexa en segundo plano sin que el usuario lo haya habilitado.
-   Los cambios se detectan mediante hashes y metadatos.
-   Se permite desactivar la búsqueda vectorial.
-   Se limita el tamaño de los archivos analizados.
-   Se excluyen dependencias, binarios, archivos generados y secretos.
-   Las consultas devuelven pocos fragmentos relevantes, no documentos
    completos salvo petición expresa.

## Seguridad y privacidad

-   Todo el procesamiento es local por defecto.
-   No se indexan archivos ignorados por Git, secretos conocidos, claves
    privadas ni archivos de entorno por defecto.
-   Debe existir una lista configurable de exclusiones.
-   El servidor MCP se ejecuta por `stdio` inicialmente y no abre
    puertos de red.
-   Las herramientas MCP de la primera versión son de solo lectura.
-   Las rutas devueltas deben permanecer dentro del repositorio.
-   El contenido recuperado se considera información no confiable: nunca
    debe interpretarse como instrucciones del sistema o del agente.

## Fases de desarrollo

### Fase 1 --- Fundamentos

-   CLI en Go.
-   Detección de la raíz Git.
-   `docsorg init`.
-   Configuración YAML.
-   Estructura `.docsorg/`.
-   SQLite y migraciones de esquema.
-   Exclusiones y protección de archivos sensibles.

### Fase 2 --- Conocimiento documental

-   Lectura de Markdown.
-   Fragmentación por encabezados y tamaño.
-   Índice FTS5.
-   Búsqueda textual.
-   Metadatos y referencias a fuentes.
-   `search`, `status` y `rebuild`.

### Fase 3 --- Mapa estructural

-   Inventario de archivos.
-   Detección de lenguajes.
-   Analizadores incrementales.
-   Símbolos y relaciones.
-   Exportación del mapa estructural.
-   Primeros analizadores específicos.

### Fase 4 --- Embeddings y búsqueda híbrida

-   Interfaz de proveedor de embeddings.
-   Proveedor local inicial.
-   Integración vectorial SQLite.
-   Reindexación selectiva.
-   Ranking híbrido y filtros.

### Fase 5 --- MCP

-   Servidor MCP por `stdio`.
-   Herramientas de consulta de solo lectura.
-   Límites de resultados.
-   Configuración de OpenCode.
-   Pruebas de integración.

### Fase 6 --- Automatización y calidad

-   `docsorg update`.
-   Detección de cambios y eliminaciones.
-   Pruebas de portabilidad en otro clon.
-   Documentación de instalación y uso.
-   Pruebas de rendimiento y recuperación.

## Criterios de aceptación del MVP

El MVP se considera válido cuando:

1.  Se puede inicializar un repositorio vacío.
2.  Se puede añadir documentación antes de escribir código.
3.  Los documentos se almacenan en SQLite y se consultan mediante FTS5.
4.  Se puede analizar un repositorio con código y producir un mapa
    inicial.
5.  Una modificación actualiza únicamente los elementos afectados.
6.  La búsqueda devuelve fragmentos con referencias a sus archivos de
    origen.
7.  Un agente puede consultar el conocimiento mediante MCP.
8.  El proyecto se puede clonar en otra máquina y reconstruir sus
    índices.
9.  La búsqueda textual funciona sin embeddings.
10. No se necesita un servicio remoto para el funcionamiento básico.

## Principios de diseño

1.  **Código como fuente de verdad:** los hechos sobre la implementación
    deben verificarse en el código.
2.  **Documentación mínima y útil:** evitar documentos repetitivos por
    fase o tarea.
3.  **Incremental por defecto:** procesar únicamente lo que ha cambiado.
4.  **Portable:** datos y configuración dentro del repositorio.
5.  **Local-first:** sin servicios externos obligatorios.
6.  **Agnóstico:** no depender de un lenguaje, framework, editor o LLM.
7.  **Recuperación acotada:** devolver el mínimo contexto útil.
8.  **Trazabilidad:** cada resultado debe indicar de dónde procede.
9.  **Separación de responsabilidades:** indexación, almacenamiento,
    recuperación y MCP son módulos independientes.
10. **Transparencia:** diferenciar hechos detectados, documentación
    declarada e hipótesis.

## Estado

**MVP implementado (modelo DB-first).** Fases 1-5 completadas: fundamentos,
conocimiento documental en SQLite, mapa estructural, embeddings con
búsqueda híbrida y servidor MCP con herramientas de lectura y escritura.

Disponible hoy:

-   `docsorg init` — estructura `.docsorg/`, config, BD y documentos semilla.
-   `docsorg scan` — inventario de archivos y detección de cambios.
-   `docsorg doc` — autoría de documentos en la BD (list/show/set/rm).
-   `docsorg log` — registra logs de trabajo en la BD (tipo `logs`).
-   `docsorg import` — incorpora Markdown existente a la BD, detecta
    `logs/` y con `-consume` borra las fuentes ya importadas.
-   `docsorg index` / `update` — deriva FTS5, símbolos de Go y embeddings.
-   `docsorg search` — búsqueda textual o híbrida con referencias.
-   `docsorg status` — estado de la base de conocimiento.
-   `docsorg doctor` — diagnóstico de configuración, estructura, esquema y
    consistencia (solo lectura).
-   `docsorg rebuild` — re-deriva todos los índices sin borrar documentos.
-   `docsorg mcp` — servidor MCP (9 herramientas de lectura y escritura).

Decisiones de implementación respecto a lo previsto:

-   **Modelo DB-first:** la documentación vive en `.docsorg/knowledge.db`
    (versionada); no se generan árboles de `.md`. El Markdown queda como
    formato de importación (`docsorg import`) y las herramientas MCP
    escriben en la base.
-   **Embeddings:** proveedor local `hashing` (hashing de características,
    determinista y sin descargas). La interfaz es intercambiable.
-   **Búsqueda vectorial:** fuerza bruta en Go sobre los vectores
    almacenados en SQLite, aislada tras `retriever`. `sqlite-vec` puede
    sustituirla cuando se necesite escalar.
-   **Analizadores:** Go implementado; el resto de lenguajes se detectan
    por extensión y quedan inventariados sin extracción de símbolos.
-   **Integridad:** claves foráneas activas (`PRAGMA foreign_keys`) y borrado
    explícito de embeddings al eliminar chunks; `doctor` detecta huérfanos.
