# EU DSS (LGPL 2.1) as a web service, only for run.sh next to this file. Firmisto does not ship it and links
# nothing of it. The recipe is testfiles/dss/Dockerfile.dss of pdfsign, see THIRD_PARTY_NOTICES.md.
FROM maven:3.9-eclipse-temurin-17@sha256:1a352420f7aba21f5ad08df31bab55f74c013fb491f1ae8ab1dd7ff9ed698584

RUN apt-get update && apt-get install -y git && rm -rf /var/lib/apt/lists/*

# esig/dss-demonstrations, tag 6.3
ARG DSS_COMMIT=1f107298c8de0a11b693a4ad3fe433991e2f569c
WORKDIR /app/dss-demonstrations
RUN git init -q . && \
    git fetch -q --depth 1 https://github.com/esig/dss-demonstrations.git "$DSS_COMMIT" && \
    git checkout -q FETCH_HEAD

ENV MAVEN_OPTS="-Xmx2048m"
RUN mvn -B -q clean install -pl dss-demo-webapp -am -DskipTests -Dmaven.javadoc.skip=true -Dmdep.skip=true

EXPOSE 8080
CMD ["mvn", "-B", "-pl", "dss-demo-webapp", "spring-boot:run", "-Dmdep.skip=true", "-Dspring-boot.run.jvmArguments=-Xmx1g"]
