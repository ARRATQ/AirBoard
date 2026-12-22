# Ajustes y seguimiento

## Resumen

[Resumen](/admin) resume la actividad: **Cifras clave** y elementos **Pendiente**.

## Ajustes

[Ajustes](/admin/settings) personaliza el portal:

- **General**: nombre e icono de la aplicación, títulos y mensajes del inicio, número de artículos en las noticias, imagen de la banda de inicio (tema claro y oscuro);
- **Mensajes dinámicos**: los mensajes que desfilan en la banda de inicio;
- **Acceso y autenticación**: registro abierto o no, y elección del **grupo predeterminado** de las nuevas cuentas;
- **Apariencia**: las paletas de colores del portal;
- **Zona de peligro**: reinicio de la base de datos. Úsela solo si sabe lo que hace: borra datos.

## Asistentes de IA

En **Acceso y autenticación**, **Permitir la conexión de asistentes de IA** permite que Claude, u otro asistente compatible con MCP, publique artículos, eventos, encuestas y anuncios.

1. Active la opción y guarde.
2. Copie la dirección mostrada y añádala en el asistente como conector personalizado.
3. Inicie sesión en AirBoard y haga clic en **Permitir**.

El asistente tiene los mismos permisos que la persona que lo autorizó, publica en su nombre y no puede eliminar nada. **Desconectar** retira el acceso de inmediato.

## Inicio de sesión OAuth

[Inicio de sesión OAuth](/admin/oauth) configura la conexión con Microsoft o Google:

1. Haga clic en **Configurar** para el proveedor.
2. Pegue el **ID de cliente** y el **Secreto de cliente** obtenidos en la consola del proveedor.
3. Copie la **URI de redirección** en esa consola.
4. Marque **Activar este proveedor OAuth**: su botón aparece en la página de conexión.

## Correo

[Correo](/admin/email) configura el envío de notificaciones: servidor de envío, **Plantillas de email** e **Historial de envíos**.

## Estadísticas e informes

- [Estadísticas](/admin/analytics): clics en los recursos, usuarios únicos, horas punta, recursos más usados. **Exportar los datos** descarga las cifras.
- [Informes](/admin/reports): actividad por rol, grupo y usuario (lecturas, votos, publicaciones, principales contribuyentes).

## Chatbots

[Chatbots](/admin/chatbots) añade asistentes al portal: **Nuevo Chatbot**, luego el **Nombre** y la **URL del webhook n8n**. **Activar** / **Desactivar** los muestra u oculta a los usuarios.

> **Bueno saber**: no pegue nunca un secreto (contraseña, secreto de cliente) en otro lugar que su propio campo.
