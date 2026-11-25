FROM nginx:alpine
COPY index.html /usr/share/nginx/html/
COPY estilos.css /usr/share/nginx/html/
COPY app.js /usr/share/nginx/html/
# nginx corre como el usuario "nginx", no como root. Si los archivos quedan
# sin permiso de lectura para otros, responde 403.
RUN chmod 644 /usr/share/nginx/html/index.html \
              /usr/share/nginx/html/estilos.css \
              /usr/share/nginx/html/app.js
EXPOSE 80
